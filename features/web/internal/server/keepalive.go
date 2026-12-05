package server

import (
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// sseKeepAliveInterval is how often an idle SSE stream emits a comment ping.
const sseKeepAliveInterval = 15 * time.Second

// wrapSSEKeepAlive returns a ReadCloser that injects ": ping\n\n" while upstream is idle.
func wrapSSEKeepAlive(upstream io.ReadCloser, interval time.Duration) io.ReadCloser {
	if interval <= 0 {
		interval = sseKeepAliveInterval
	}
	pr, pw := io.Pipe()
	var lastUnix atomic.Int64
	lastUnix.Store(time.Now().UnixNano())
	var once sync.Once

	stop := func(err error) {
		once.Do(func() {
			_ = pw.CloseWithError(err)
			_ = upstream.Close()
		})
	}

	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := upstream.Read(buf)
			if n > 0 {
				lastUnix.Store(time.Now().UnixNano())
				if _, werr := pw.Write(buf[:n]); werr != nil {
					stop(werr)
					return
				}
			}
			if err != nil {
				if err == io.EOF {
					stop(io.EOF)
				} else {
					stop(err)
				}
				return
			}
		}
	}()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		ping := []byte(": ping\n\n")
		for range ticker.C {
			last := time.Unix(0, lastUnix.Load())
			if time.Since(last) < interval {
				continue
			}
			lastUnix.Store(time.Now().UnixNano())
			if _, err := pw.Write(ping); err != nil {
				return
			}
		}
	}()

	return &keepAliveBody{ReadCloser: pr, stop: func() { stop(io.ErrClosedPipe) }}
}

type keepAliveBody struct {
	io.ReadCloser
	stop func()
}

func (b *keepAliveBody) Close() error {
	b.stop()
	return b.ReadCloser.Close()
}
