// Package capstdio implements the capability side-channel that mcphub and a
// container skill share over the skill's stdio: a newline-delimited stream
// where lines prefixed with Sentinel are capability frames and every other
// line is clean MCP JSON-RPC. This package is the single source of truth for
// the wire protocol — the hub wires Mux into its container MCP client, and
// skill authors use Client (vendored into the public Skill SDK as
// github.com/iskradevs/skillsdk/capstdio).
// См. docs/superpowers/specs/2026-07-02-skill-caps-phase0-design.md.
package capstdio

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Sentinel marks a cap side-channel line on a container's stdio. MCP JSON-RPC
// messages are newline-delimited JSON objects that always start with '{',
// never this control byte (ASCII record separator), so the MCP stream and the
// cap side-channel never collide on the same pipe.
const Sentinel = 0x1e

// DefaultWriteTimeout bounds one write to the underlying stream when it
// supports write deadlines. A well-behaved peer drains its end continuously —
// even a 1 MiB frame completes in milliseconds over a local pipe — so only a
// peer that stopped reading can hold a write this long. On timeout the whole
// stream is failed: a connection whose write deadline expired mid-line cannot
// be trusted afterwards, and failing lets the hub discard the instance instead
// of leaking a wedged-busy slot (the head-of-line wedge).
const DefaultWriteTimeout = 10 * time.Second

// ErrMuxClosed is the terminal error after an explicit Close.
var ErrMuxClosed = errors.New("capstdio: mux closed")

// writeDeadliner is the optional capability of the raw stream that enables
// bounded writes (net.Conn, net.Pipe and pollable *os.File all provide it).
type writeDeadliner interface {
	SetWriteDeadline(t time.Time) error
}

// Mux wraps a raw bidirectional stdio stream and splits the newline-delimited
// traffic into two logical channels. Lines prefixed with Sentinel are cap
// frames, delivered (sentinel and trailing newline stripped) to onFrame; every
// other line is clean MCP, exposed through Read. MCP writes pass through
// Write; cap frames go through SendFrame, serialized against MCP writes by one
// mutex so a frame never interleaves mid-line. Any write error or timeout
// fails the whole mux (see fail).
type Mux struct {
	raw     io.ReadWriteCloser
	wd      writeDeadliner // nil when raw cannot set write deadlines
	timeout time.Duration
	pr      *io.PipeReader // clean MCP bytes for the transport
	pw      *io.PipeWriter
	onFrame func([]byte)
	maxLine int

	wmu sync.Mutex // serializes Write and SendFrame; also guards wd downgrade

	failOnce sync.Once
	terminal error         // set inside failOnce before done is closed
	done     chan struct{} // closed once the mux is failed/closed
}

// NewMux starts the read loop and returns the mux. maxLine bounds a single
// line (MCP message or cap frame); a longer line fails the stream rather than
// letting a peer exhaust memory. writeTimeout bounds each write when the raw
// stream supports deadlines; zero disables the bound. onFrame may be nil
// (frames are dropped); it is invoked sequentially from the read loop.
func NewMux(raw io.ReadWriteCloser, maxLine int, writeTimeout time.Duration, onFrame func([]byte)) *Mux {
	pr, pw := io.Pipe()
	m := &Mux{
		raw:     raw,
		timeout: writeTimeout,
		pr:      pr,
		pw:      pw,
		onFrame: onFrame,
		maxLine: maxLine,
		done:    make(chan struct{}),
	}
	if writeTimeout > 0 {
		if wd, ok := raw.(writeDeadliner); ok {
			m.wd = wd
		}
	}
	go m.readLoop()
	return m
}

// readLoop reads the raw stream line by line, routing cap frames to onFrame
// and MCP lines to the pipe the transport reads. It ends when the raw reader
// errors (EOF, closed) or a line exceeds maxLine, failing the mux so writers
// and watchers unwind too.
func (m *Mux) readLoop() {
	br := bufio.NewReader(m.raw)
	for {
		line, err := readLimitedLine(br, m.maxLine)
		if len(line) > 0 {
			if line[0] == Sentinel {
				if m.onFrame != nil {
					payload := bytes.TrimRight(line[1:], "\n")
					if len(payload) > 0 {
						m.onFrame(payload)
					}
				}
			} else if _, werr := m.pw.Write(line); werr != nil {
				m.fail(werr)
				return
			}
		}
		if err != nil {
			m.fail(err)
			return
		}
	}
}

// readLimitedLine reads through the next '\n' (inclusive) but fails if the
// line would exceed limit bytes before a newline arrives.
func readLimitedLine(br *bufio.Reader, limit int) ([]byte, error) {
	var buf []byte
	for {
		b, err := br.ReadByte()
		if err != nil {
			return buf, err
		}
		buf = append(buf, b)
		if b == '\n' {
			return buf, nil
		}
		if len(buf) > limit {
			return buf, fmt.Errorf("capstdio: line exceeds %d bytes", limit)
		}
	}
}

// Read yields clean MCP bytes to the transport.
func (m *Mux) Read(p []byte) (int, error) { return m.pr.Read(p) }

// Write forwards MCP bytes to the raw stream, serialized against cap frames
// and bounded by the write timeout.
func (m *Mux) Write(p []byte) (int, error) {
	m.wmu.Lock()
	defer m.wmu.Unlock()
	return m.writeLocked(p)
}

// SendFrame writes one sentinel-framed cap line, atomically with respect to
// MCP writes and bounded by the write timeout.
func (m *Mux) SendFrame(payload []byte) error {
	m.wmu.Lock()
	defer m.wmu.Unlock()
	buf := make([]byte, 0, len(payload)+2)
	buf = append(buf, Sentinel)
	buf = append(buf, payload...)
	buf = append(buf, '\n')
	_, err := m.writeLocked(buf)
	return err
}

// writeLocked performs one bounded write. Caller holds wmu. Any error —
// including a deadline timeout — fails the whole mux: after a deadline expires
// mid-write the stream may hold a partial line, so no further traffic on it
// can be trusted. A raw stream that reports os.ErrNoDeadline downgrades to
// unbounded writes instead of failing (guest stdio may not be pollable).
func (m *Mux) writeLocked(p []byte) (int, error) {
	select {
	case <-m.done:
		return 0, m.terminal
	default:
	}
	if m.wd != nil {
		if err := m.wd.SetWriteDeadline(time.Now().Add(m.timeout)); err != nil {
			if errors.Is(err, os.ErrNoDeadline) {
				m.wd = nil
			} else {
				err = fmt.Errorf("capstdio: set write deadline: %w", err)
				m.fail(err)
				return 0, err
			}
		}
	}
	n, err := m.raw.Write(p)
	if err != nil {
		err = fmt.Errorf("capstdio: write: %w", err)
		m.fail(err)
		return n, err
	}
	if m.wd != nil {
		_ = m.wd.SetWriteDeadline(time.Time{})
	}
	return n, nil
}

// fail terminates the mux once: the MCP reader gets err from Read, the raw
// stream is closed (unblocking a reader, or a writer stuck on a peer that
// stopped draining), and Done is closed for watchers.
func (m *Mux) fail(err error) {
	m.failOnce.Do(func() {
		if err == nil {
			err = ErrMuxClosed
		}
		m.terminal = err
		_ = m.pw.CloseWithError(err)
		_ = m.raw.Close()
		close(m.done)
	})
}

// Done is closed when the mux reaches its terminal state (peer EOF, oversized
// line, write failure/timeout, or Close).
func (m *Mux) Done() <-chan struct{} { return m.done }

// Err returns the terminal error once Done is closed, nil before.
func (m *Mux) Err() error {
	select {
	case <-m.done:
		return m.terminal
	default:
		return nil
	}
}

// Close tears down the mux and the underlying stdio. Safe to call more than once.
func (m *Mux) Close() error {
	m.fail(ErrMuxClosed)
	_ = m.pr.Close()
	return nil
}
