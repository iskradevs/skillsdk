//go:build !ci_env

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
	t.Helper()
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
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

// begin/end precede a normal MCP message on the real ordered stream. Reading
// that message proves the previous frame applied, as in a real MCP tool handler.
func (h *scriptedHub) synchronize(c *Client) {
	h.t.Helper()
	const barrier = "{\"jsonrpc\":\"2.0\",\"method\":\"test/barrier\"}\n"
	type readResult struct {
		data string
		err  error
	}
	done := make(chan readResult, 1)
	go func() {
		data := make([]byte, len(barrier))
		_, err := io.ReadFull(c, data)
		done <- readResult{string(data), err}
	}()
	if _, err := h.conn.Write([]byte(barrier)); err != nil {
		h.t.Fatal(err)
	}
	select {
	case result := <-done:
		if result.err != nil || result.data != barrier {
			h.t.Fatalf("MCP barrier=%q err=%v", result.data, result.err)
		}
	case <-time.After(5 * time.Second):
		h.t.Fatal("ordered MCP barrier was not delivered")
	}
}

func TestClientInvokeWindowLifecycle(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	c := NewClient(guestSide)
	defer c.Close()
	hub := newScriptedHub(t, hubSide)
	_, err := c.Invoke(t.Context(), "kv", json.RawMessage(`{}`))
	var env *EnvError
	if !errors.As(err, &env) || env.Code != "cap_no_invocation" {
		t.Fatalf("before begin: %v", err)
	}

	hub.send(`{"t":"begin","token":"tok-1"}`)
	hub.synchronize(c)

	done := make(chan struct{})
	var got json.RawMessage
	var invErr error
	go func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		got, invErr = c.Invoke(ctx, "kv", json.RawMessage(`{"op":"get","key":"k"}`))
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
	if req.T != "cap" || req.Token != "tok-1" || req.Cap != "kv" || string(req.Args) != `{"op":"get","key":"k"}` {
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
	hub.send(`{"t":"end"}`)
	hub.synchronize(c)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err = c.Invoke(ctx, "kv", json.RawMessage(`{}`))
	if !errors.As(err, &env) || env.Code != "cap_no_invocation" {
		t.Fatalf("after end: %v", err)
	}
}

func TestClientEnvErrorSurfaced(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	c := NewClient(guestSide)
	defer c.Close()
	hub := newScriptedHub(t, hubSide)

	hub.send(`{"t":"begin","token":"tok-3"}`)
	hub.synchronize(c)
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := c.Invoke(ctx, "secret", json.RawMessage(`{}`))
		done <- err
	}()
	var req struct{ ID int64 }
	mustUnmarshalT(t, hub.readFrame(), &req)
	hub.send(`{"t":"res","id":` + itoa(req.ID) + `,"error":{"code":"capability_not_declared","message":"nope","details":{"required":"secret"}}}`)
	err := <-done
	var env *EnvError
	if !errors.As(err, &env) || env.Code != "capability_not_declared" || env.Message != "nope" || string(env.Details) != `{"required":"secret"}` {
		t.Fatalf("err = %v, want capability_not_declared", err)
	}
}

func TestClientConcurrentInvokes(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	c := NewClient(guestSide)
	defer c.Close()
	hub := newScriptedHub(t, hubSide)
	hub.send(`{"t":"begin","token":"tok-4"}`)
	hub.synchronize(c)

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
			args, _ := json.Marshal(map[string]int{"caller": i + 1})
			res, err := c.Invoke(ctx, "kv", args)
			errs[i], results[i] = err, string(res)
		}(i)
	}
	// Bind each independent caller nonce to its request ID. Reverse responses:
	// nonempty results alone would not detect delivery to the wrong caller.
	type request struct {
		T, Token, Cap string
		ID            int64
		Args          struct{ Caller int }
	}
	requests := make([]request, 0, n)
	ids := map[int64]bool{}
	callers := map[int]bool{}
	for i := 0; i < n; i++ {
		var req request
		mustUnmarshalT(t, hub.readFrame(), &req)
		if req.T != "cap" || req.Token != "tok-4" || req.Cap != "kv" || ids[req.ID] || req.Args.Caller < 1 || req.Args.Caller > n || callers[req.Args.Caller] {
			t.Fatalf("invalid/duplicate request: %+v", req)
		}
		ids[req.ID], callers[req.Args.Caller] = true, true
		requests = append(requests, req)
	}
	for i := len(requests) - 1; i >= 0; i-- {
		req := requests[i]
		hub.send(`{"t":"res","id":` + itoa(req.ID) + `,"result":{"caller":` + itoa(int64(req.Args.Caller)) + `}}`)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("invoke %d: %v", i, err)
		}
		var result struct{ Caller int }
		mustUnmarshalT(t, []byte(results[i]), &result)
		if result.Caller != i+1 {
			t.Fatalf("invoke%d received caller%d", i, result.Caller)
		}
	}
}

func TestClientStreamDeathFailsPending(t *testing.T) {
	guestSide, hubSide := net.Pipe()
	c := NewClient(guestSide)
	defer c.Close()
	hub := newScriptedHub(t, hubSide)
	hub.send(`{"t":"begin","token":"tok-5"}`)
	hub.synchronize(c)

	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := c.Invoke(ctx, "kv", json.RawMessage(`{}`))
		done <- err
	}()
	_ = hub.readFrame() // request is in flight
	_ = hubSide.Close() // hub dies

	select {
	case err := <-done:
		var env *EnvError
		if !errors.As(err, &env) || env.Code != "cap_transport" {
			t.Fatalf("stream death error=%v, want cap_transport", err)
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
