//go:build !ci_env

package capstdio

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// rwc adapts separate read/write buffers into an io.ReadWriteCloser for the mux.
type rwc struct {
	r io.Reader
	w io.Writer
}

func (x rwc) Read(p []byte) (int, error)  { return x.r.Read(p) }
func (x rwc) Write(p []byte) (int, error) { return x.w.Write(p) }
func (x rwc) Close() error                { return nil }

func TestMuxSplitsFramesFromMCP(t *testing.T) {
	// Raw container stdout: one cap frame (sentinel-prefixed) between two MCP lines.
	raw := "{\"jsonrpc\":\"2.0\",\"id\":1}\n" +
		string(rune(Sentinel)) + "{\"t\":\"cap\",\"id\":7}\n" +
		"{\"jsonrpc\":\"2.0\",\"id\":2}\n"
	var frames [][]byte
	var mu sync.Mutex
	m := NewMux(rwc{r: bytes.NewBufferString(raw), w: io.Discard}, 1<<20, 0, func(f []byte) {
		mu.Lock()
		frames = append(frames, append([]byte(nil), f...))
		mu.Unlock()
	})

	got, err := io.ReadAll(m)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	want := "{\"jsonrpc\":\"2.0\",\"id\":1}\n{\"jsonrpc\":\"2.0\",\"id\":2}\n"
	if string(got) != want {
		t.Fatalf("mcp stream = %q, want %q", got, want)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(frames) != 1 || string(frames[0]) != `{"t":"cap","id":7}` {
		t.Fatalf("cap frames = %q, want one {\"t\":\"cap\",\"id\":7}", frames)
	}
}

func TestMuxSendFrameIsSentinelFramed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout time.Duration
	}{{"disabled deadline", 0}, {"no deadline interface", time.Second}} {
		t.Run(tc.name, func(t *testing.T) {
			// Keep reader alive until teardown so EOF cannot race the write.
			blockR, blockW := io.Pipe()
			defer blockW.Close()
			var out bytes.Buffer
			m := NewMux(rwc{r: blockR, w: &out}, 1<<20, tc.timeout, nil)
			defer m.Close()
			if err := m.SendFrame([]byte(`{"t":"res","id":7}`)); err != nil {
				t.Fatal(err)
			}
			want := string(rune(Sentinel)) + `{"t":"res","id":7}` + "\n"
			if out.String() != want {
				t.Fatalf("sent=%q want=%q", out.String(), want)
			}
		})
	}
}

func TestMuxRejectsOverlongLine(t *testing.T) {
	raw := bytes.Repeat([]byte("A"), 100) // no newline, exceeds maxLine
	m := NewMux(rwc{r: bytes.NewReader(raw), w: io.Discard}, 16, 0, nil)
	if _, err := io.ReadAll(m); err == nil {
		t.Fatal("want error for overlong line, got nil")
	}
}

// TestMuxWriteDeadlineFailsWedgedPeer is the core wedge fix: a peer that stops
// reading its end (net.Pipe is unbuffered, so any unread write blocks) must not
// block SendFrame forever — the write times out, the mux fails, and both write
// paths return errors instead of hanging.
func TestMuxWriteDeadlineFailsWedgedPeer(t *testing.T) {
	local, remote := net.Pipe() // remote is never read: simulated hostile peer
	defer remote.Close()

	m := NewMux(local, 1<<20, 200*time.Millisecond, nil)
	completed := make(chan error, 1)
	go func() { completed <- m.SendFrame([]byte(`{"t":"res","id":1}`)) }()
	select {
	case err := <-completed:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("want write deadline failure, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("wedged write did not reach its terminal deadline within hang guard")
	}
	// The mux is failed: Done is closed, Err is set, further writes fail fast.
	select {
	case <-m.Done():
	case <-time.After(time.Second):
		t.Fatal("Done not closed after write timeout")
	}
	if m.Err() == nil {
		t.Fatal("Err must be non-nil after failure")
	}
	if _, err := m.Write([]byte("{}\n")); err == nil {
		t.Fatal("Write after failure must error")
	}
	// The MCP reader side observes the terminal error too.
	buf := make([]byte, 1)
	if _, err := m.Read(buf); err == nil {
		t.Fatal("Read after failure must error")
	}
}

// noDeadlineStream is a raw stream whose SetWriteDeadline always reports
// os.ErrNoDeadline, like a non-pollable stdio pipe.
type noDeadlineStream struct {
	rwc
}

func (s noDeadlineStream) SetWriteDeadline(time.Time) error {
	return os.ErrNoDeadline
}

// A stream rejecting deadline support still delivers subsequent capability writes.
func TestMuxUnsupportedDeadlineKeepsWritesAvailable(t *testing.T) {
	blockR, blockW := io.Pipe()
	defer blockW.Close() // EOF only at teardown
	var out bytes.Buffer
	m := NewMux(noDeadlineStream{rwc: rwc{r: blockR, w: &out}}, 1<<20, time.Second, nil)
	if err := m.SendFrame([]byte(`{"t":"a"}`)); err != nil {
		t.Fatalf("first SendFrame must succeed via downgrade, got: %v", err)
	}
	if err := m.SendFrame([]byte(`{"t":"b"}`)); err != nil {
		t.Fatalf("second SendFrame after downgrade: %v", err)
	}
	want := string(rune(Sentinel)) + `{"t":"a"}` + "\n" + string(rune(Sentinel)) + `{"t":"b"}` + "\n"
	if out.String() != want {
		t.Fatalf("delivered=%q want=%q", out.String(), want)
	}
}

// TestMuxCloseSemantics: explicit Close reaches the terminal state — Done is
// closed, Err reports ErrMuxClosed, and both write paths fail fast.
func TestMuxCloseSemantics(t *testing.T) {
	blockR, blockW := io.Pipe()
	defer blockW.Close() // EOF only at teardown
	var out bytes.Buffer
	m := NewMux(rwc{r: blockR, w: &out}, 1<<20, 0, nil)
	if err := m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-m.Done():
	case <-time.After(time.Second):
		t.Fatal("Done not closed after Close")
	}
	if !errors.Is(m.Err(), ErrMuxClosed) {
		t.Fatalf("Err = %v, want ErrMuxClosed", m.Err())
	}
	if _, err := m.Write([]byte("{}\n")); err == nil {
		t.Fatal("Write after Close must error")
	}
	if err := m.SendFrame([]byte(`{"t":"x"}`)); err == nil {
		t.Fatal("SendFrame after Close must error")
	}
}

// TestMuxReadLoopEOFClosesDone: stream end propagates through fail() so
// watchers (guest client) see Done/Err.
func TestMuxReadLoopEOFClosesDone(t *testing.T) {
	m := NewMux(rwc{r: strings.NewReader("{\"jsonrpc\":\"2.0\"}\n"), w: io.Discard}, 1<<20, 0, nil)
	if _, err := io.ReadAll(m); err != nil {
		t.Fatalf("drain: %v", err)
	}
	select {
	case <-m.Done():
	case <-time.After(time.Second):
		t.Fatal("Done not closed after EOF")
	}
	if !errors.Is(m.Err(), io.EOF) {
		t.Fatalf("Err = %v, want io.EOF", m.Err())
	}
}
