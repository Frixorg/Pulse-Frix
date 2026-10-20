package sshx

import (
	"io"
	"testing"
	"time"
)

// pipeTerm is a Terminal whose output the test writes.
type pipeTerm struct {
	r *io.PipeReader
	w *io.PipeWriter
}

func (p *pipeTerm) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipeTerm) Write(b []byte) (int, error) { return len(b), nil }
func (p *pipeTerm) Resize(int, int) error       { return nil }
func (p *pipeTerm) Close() error                { return p.w.Close() }

func recv(t *testing.T, feed <-chan []byte) string {
	t.Helper()
	select {
	case b := <-feed:
		return string(b)
	case <-time.After(2 * time.Second):
		t.Fatal("no output")
		return ""
	}
}

func TestSessionResumesAfterDetach(t *testing.T) {
	r, w := io.Pipe()
	s := &Session{term: &pipeTerm{r, w}}
	go s.pump()

	feed, replay, from, err := s.Attach(0)
	if err != nil || len(replay) != 0 || from != 0 {
		t.Fatalf("first attach: %v %q %d", err, replay, from)
	}
	_, _ = w.Write([]byte("hello "))
	if got := recv(t, feed); got != "hello " {
		t.Fatalf("live output %q", got)
	}

	// The transport drops; the shell keeps producing output.
	s.Detach(feed)
	_, _ = w.Write([]byte("world"))
	time.Sleep(50 * time.Millisecond)

	feed2, replay, from, err := s.Attach(6)
	if err != nil || string(replay) != "world" || from != 6 {
		t.Fatalf("resume: %v %q %d", err, replay, from)
	}
	if s.Superseded(feed) {
		t.Fatal("a detached feed is not a takeover")
	}

	// A second tab takes over; the first must not reconnect on its own.
	_, _, _, _ = s.Attach(0)
	if _, open := <-feed2; open || !s.Superseded(feed2) {
		t.Fatal("takeover should close and mark the older feed")
	}

	_ = w.Close()
	time.Sleep(50 * time.Millisecond)
	if !s.Ended() {
		t.Fatal("session should end with the shell")
	}
	if _, _, _, err := s.Attach(0); err != ErrSessionClosed {
		t.Fatalf("attach after exit: %v", err)
	}
}
