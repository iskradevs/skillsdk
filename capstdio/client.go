package capstdio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Frame type tags on the cap side-channel wire.
const (
	frameCap   = "cap"   // guest -> hub: capability request
	frameRes   = "res"   // hub -> guest: response to one request
	frameBegin = "begin" // hub -> guest: a tools/call window opened (carries token)
	frameEnd   = "end"   // hub -> guest: the window closed
)

// MaxGuestLine bounds one incoming line (MCP request or cap frame). It matches
// the hub's production default for MCPHUB_CONTAINER_MAX_LINE_BYTES (1 MiB). It is
// exported as the single source of truth shared by the guest mux and the hub's
// res-frame size guard (core/runtime/capbridge.go): a cap result larger than this
// is answered with cap_result_too_large instead of a frame the guest reader would
// die on.
const MaxGuestLine = 1 << 20

// EnvError mirrors the hub's envelope error on the guest side, exactly like
// the WASM guest SDK does: the guest never imports hub packages, the JSON
// shape ({code,message,details}) is the contract.
type EnvError struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Details json.RawMessage `json:"details,omitempty"`
}

func (e *EnvError) Error() string { return e.Code + ": " + e.Message }

// reqFrame is a capability request the guest sends to the hub.
type reqFrame struct {
	T     string          `json:"t"`
	ID    int64           `json:"id"`
	Token string          `json:"token"`
	Cap   string          `json:"cap"`
	Args  json.RawMessage `json:"args"`
}

// inFrame parses any hub->guest frame (begin, end, res share one shape).
type inFrame struct {
	T      string          `json:"t"`
	Token  string          `json:"token,omitempty"`
	ID     int64           `json:"id,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *EnvError       `json:"error,omitempty"`
}

// Client is the guest side of the cap side-channel: the piece a container
// skill needs so that declaring a capability does not break its MCP session.
// It wraps the skill's raw stdio in a Mux, strips hub frames (begin/end/res)
// before the MCP server sees the stream, and lets tool handlers call
// capabilities back on the hub while a tools/call is in flight.
//
// Client itself is the clean MCP stream — pass it as the reader and writer of
// the MCP server transport:
//
//	c := capstdio.NewStdioClient()
//	srv := mcp.NewServer(&mcp.Implementation{Name: "my-skill", Version: "1"}, nil)
//	// inside a tool handler: c.Invoke(ctx, "kv", args)
//	_ = srv.Run(ctx, &mcp.IOTransport{Reader: c, Writer: c})
type Client struct {
	mux *Mux

	mu      sync.Mutex
	token   string // current invocation token; empty outside a window
	nextID  int64
	pending map[int64]chan inFrame
}

// NewClient wraps a raw bidirectional stream (the skill's stdio) and starts
// the guest-side read loop.
func NewClient(raw io.ReadWriteCloser) *Client {
	c := &Client{pending: make(map[int64]chan inFrame)}
	c.mux = NewMux(raw, MaxGuestLine, DefaultWriteTimeout, c.onFrame)
	go c.watchDown()
	return c
}

// stdioPair adapts the process stdio into one stream. SetWriteDeadline is
// forwarded to stdout so bounded writes work when the fd is pollable; the mux
// downgrades gracefully when it is not (os.ErrNoDeadline).
type stdioPair struct{}

func (stdioPair) Read(p []byte) (int, error)         { return os.Stdin.Read(p) }
func (stdioPair) Write(p []byte) (int, error)        { return os.Stdout.Write(p) }
func (stdioPair) SetWriteDeadline(t time.Time) error { return os.Stdout.SetWriteDeadline(t) }
func (stdioPair) Close() error {
	_ = os.Stdin.Close()
	return os.Stdout.Close()
}

// NewStdioClient wraps the process stdin/stdout — the standard entry point for
// a container skill.
func NewStdioClient() *Client { return NewClient(stdioPair{}) }

// Read yields clean MCP bytes for the skill's MCP server transport.
func (c *Client) Read(p []byte) (int, error) { return c.mux.Read(p) }

// Write forwards the MCP server's output to the hub.
func (c *Client) Write(p []byte) (int, error) { return c.mux.Write(p) }

// Close tears down the stream. Pending invokes fail via the down-watcher.
func (c *Client) Close() error { return c.mux.Close() }

// onFrame handles one hub frame. It runs sequentially on the mux read loop, so
// it must stay non-blocking: map bookkeeping only, delivery via buffered chans.
func (c *Client) onFrame(payload []byte) {
	var f inFrame
	if err := json.Unmarshal(payload, &f); err != nil {
		return // unknown frame; ignore rather than kill the session
	}
	switch f.T {
	case frameBegin:
		c.mu.Lock()
		c.token = f.Token
		c.mu.Unlock()
	case frameEnd:
		c.mu.Lock()
		c.token = ""
		c.mu.Unlock()
	case frameRes:
		c.mu.Lock()
		ch := c.pending[f.ID]
		delete(c.pending, f.ID)
		c.mu.Unlock()
		if ch != nil {
			ch <- f // buffered(1): exactly one delivery per pending id
		}
	}
}

// watchDown fails every pending invoke when the stream dies, so no call waits
// out its full ctx for a response that can never arrive.
func (c *Client) watchDown() {
	<-c.mux.Done()
	err := c.mux.Err()
	c.mu.Lock()
	pend := c.pending
	c.pending = make(map[int64]chan inFrame)
	c.token = ""
	c.mu.Unlock()
	for _, ch := range pend {
		ch <- inFrame{T: frameRes, Error: &EnvError{Code: "cap_transport", Message: err.Error()}}
	}
}

// Invoke performs one capability call within the current tools/call window.
// Outside a window (before the hub's begin or after end) it fails locally with
// the same cap_no_invocation code the hub would answer, saving the round-trip.
// It is safe to call from multiple goroutines; responses are routed by id.
func (c *Client) Invoke(ctx context.Context, capability string, args json.RawMessage) (json.RawMessage, error) {
	c.mu.Lock()
	tok := c.token
	if tok == "" {
		c.mu.Unlock()
		return nil, &EnvError{Code: "cap_no_invocation", Message: "no active tool invocation window"}
	}
	c.nextID++
	id := c.nextID
	ch := make(chan inFrame, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	raw, err := json.Marshal(reqFrame{T: frameCap, ID: id, Token: tok, Cap: capability, Args: args})
	if err != nil {
		c.drop(id)
		return nil, fmt.Errorf("capstdio: marshal request: %w", err)
	}
	if err := c.mux.SendFrame(raw); err != nil {
		c.drop(id)
		return nil, fmt.Errorf("capstdio: send request: %w", err)
	}
	select {
	case <-ctx.Done():
		c.drop(id)
		return nil, ctx.Err()
	case f := <-ch:
		if f.Error != nil {
			return nil, f.Error
		}
		return f.Result, nil
	}
}

// drop forgets a pending id (marshal/send failure or ctx expiry).
func (c *Client) drop(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}
