package server

import (
	"bytes"
	"io"
	"testing"
	"time"
)

func TestWrapSSEKeepAlive_EmitsPingWhenIdle(t *testing.T) {
	pr, pw := io.Pipe()
	wrapped := wrapSSEKeepAlive(pr, 40*time.Millisecond)
	defer wrapped.Close()
	defer pw.Close()

	buf := make([]byte, 64)
	deadline := time.After(2 * time.Second)
	got := make(chan []byte, 1)
	go func() {
		n, err := wrapped.Read(buf)
		if n > 0 {
			got <- append([]byte(nil), buf[:n]...)
			return
		}
		if err != nil {
			got <- nil
		}
	}()

	select {
	case b := <-got:
		if b == nil || !bytes.Contains(b, []byte(": ping")) {
			t.Fatalf("got %q, want ping comment", b)
		}
	case <-deadline:
		t.Fatal("timed out waiting for keep-alive ping")
	}
}

func TestWrapSSEKeepAlive_PassesThroughData(t *testing.T) {
	pr, pw := io.Pipe()
	wrapped := wrapSSEKeepAlive(pr, time.Hour)
	defer wrapped.Close()

	go func() {
		_, _ = pw.Write([]byte("data: hello\n\n"))
		_ = pw.Close()
	}()

	all, err := io.ReadAll(wrapped)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Contains(all, []byte("data: hello")) {
		t.Fatalf("got %q", all)
	}
}
