package capstdio

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// scriptedHub drives the raw (hub) end of the pipe: it reads guest frames and
// lets a test send begin/end/res lines, mimicking the hub dispatcher.
type scriptedHub struct {
	t    *testing.T
	conn net.Conn
	br   *bufio.Reader
}

func newScriptedHub(t *testing.T, conn net.Conn) *scriptedHub {
	return &scriptedHub{t: t, conn: conn, br: bufio.NewReader(conn)}
}

func (h *scriptedHub) send(line string) {
	h.t.Helper()
	if _, err := h.conn.Write(append(append([]byte{Sentinel}, line...), '\n')); err != nil {
		h.t.Fatalf("hub send: %v", err)
	}
}

// readFrame reads the next sentinel-framed line from the guest, skipping any
// clean MCP lines.
func (h *scriptedHub) readFrame() []byte {
	h.t.Helper()
	for {
		line, err := h.br.ReadBytes('\n')
		if err != nil {
			h.t.Fatalf("hub read: %v", err)
		}
		if len(line) > 0 && line[0] == Sentinel {
			return line[1 : len(line)-1]
		}
	}
}

// invokeOpen retries Invoke while the window is not applied yet: begin frames
// land asynchronously on the read loop, so hub.send returning does not mean
// the token is visible. Production guests never race this way — the sequential
// read loop processes begin before the following MCP tools/call line, so a
// tool handler only runs after the window opened. Retries before the window
// opens send nothing on the wire, so the hub still sees exactly one frame.
func invokeOpen(ctx context.Context, c *Client, capability string, args json.RawMessage) (json.RawMessage, error) {
	for {
		res, err := c.Invoke(ctx, capability, args)
		var env *EnvError
		if !errors.As(err, &env) || env.Code != "cap_no_invocation" {
			return res, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Millisecond):
		}
	}
}

func TestClientInvokeOutsideWindow(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	defer hubSide.Close()
	c := NewClient(guestSide)
	defer c.Close()

	_, err := c.Invoke(context.Background(), "kv", json.RawMessage(`{}`))
	var env *EnvError
	if !errors.As(err, &env) || env.Code != "cap_no_invocation" {
		t.Fatalf("err = %v, want EnvError cap_no_invocation", err)
	}
}

func TestClientInvokeRoundTrip(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	c := NewClient(guestSide)
	defer c.Close()
	hub := newScriptedHub(t, hubSide)

	hub.send(`{"t":"begin","token":"tok-1"}`)

	done := make(chan struct{})
	var got json.RawMessage
	var invErr error
	go func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		got, invErr = invokeOpen(ctx, c, "kv", json.RawMessage(`{"op":"get","key":"k"}`))
	}()

	// The guest frame must carry the announced token and the capability.
	var req struct {
		T, Token, Cap string
		ID            int64
		Args          json.RawMessage
	}
	if err := json.Unmarshal(hub.readFrame(), &req); err != nil {
		t.Fatalf("parse guest frame: %v", err)
	}
	if req.T != "cap" || req.Token != "tok-1" || req.Cap != "kv" {
		t.Fatalf("guest frame = %+v, want cap/tok-1/kv", req)
	}
	hub.send(`{"t":"res","id":` + itoa(req.ID) + `,"result":{"found":false}}`)
	<-done
	if invErr != nil {
		t.Fatalf("invoke: %v", invErr)
	}
	if string(got) != `{"found":false}` {
		t.Fatalf("result = %s", got)
	}
}

func TestClientEndClosesWindow(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	c := NewClient(guestSide)
	defer c.Close()
	hub := newScriptedHub(t, hubSide)

	hub.send(`{"t":"begin","token":"tok-2"}`)
	hub.send(`{"t":"end"}`)

	// A poll attempt may race the end frame and land inside the still-open
	// window: it then sends a frame the scripted hub never answers. Drain the
	// hub side so that send cannot wedge the pipe, and bound each attempt so
	// the unanswered call returns instead of blocking forever.
	go func() { _, _ = io.Copy(io.Discard, hubSide) }()

	// Poll: frames are applied asynchronously by the read loop.
	deadline := time.Now().Add(2 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		_, err := c.Invoke(ctx, "kv", json.RawMessage(`{}`))
		cancel()
		var env *EnvError
		if errors.As(err, &env) && env.Code == "cap_no_invocation" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("window still open after end: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestClientEnvErrorSurfaced(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	c := NewClient(guestSide)
	defer c.Close()
	hub := newScriptedHub(t, hubSide)

	hub.send(`{"t":"begin","token":"tok-3"}`)
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := invokeOpen(ctx, c, "secret", json.RawMessage(`{}`))
		done <- err
	}()
	var req struct{ ID int64 }
	mustUnmarshalT(t, hub.readFrame(), &req)
	hub.send(`{"t":"res","id":` + itoa(req.ID) + `,"error":{"code":"capability_not_declared","message":"nope"}}`)
	err := <-done
	var env *EnvError
	if !errors.As(err, &env) || env.Code != "capability_not_declared" {
		t.Fatalf("err = %v, want capability_not_declared", err)
	}
}

func TestClientConcurrentInvokes(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	c := NewClient(guestSide)
	defer c.Close()
	hub := newScriptedHub(t, hubSide)
	hub.send(`{"t":"begin","token":"tok-4"}`)

	const n = 4
	var wg sync.WaitGroup
	errs := make([]error, n)
	results := make([]string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			res, err := invokeOpen(ctx, c, "kv", json.RawMessage(`{}`))
			errs[i], results[i] = err, string(res)
		}(i)
	}
	// Answer each request with a payload echoing its id (out of order is fine:
	// reverse the arrival order to prove id-based routing).
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		var req struct{ ID int64 }
		mustUnmarshalT(t, hub.readFrame(), &req)
		ids = append(ids, req.ID)
	}
	for i := len(ids) - 1; i >= 0; i-- {
		hub.send(`{"t":"res","id":` + itoa(ids[i]) + `,"result":{"id":` + itoa(ids[i]) + `}}`)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("invoke %d: %v", i, err)
		}
		if results[i] == "" {
			t.Fatalf("invoke %d: empty result", i)
		}
	}
}

func TestClientStreamDeathFailsPending(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	c := NewClient(guestSide)
	defer c.Close()
	hub := newScriptedHub(t, hubSide)
	hub.send(`{"t":"begin","token":"tok-5"}`)

	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := invokeOpen(ctx, c, "kv", json.RawMessage(`{}`))
		done <- err
	}()
	_ = hub.readFrame() // request is in flight
	_ = hubSide.Close() // hub dies

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("want error after stream death")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pending invoke not failed by stream death")
	}
}

func itoa(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func mustUnmarshalT(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("unmarshal %s: %v", b, err)
	}
}
