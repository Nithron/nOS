package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"
)

// transferIdleTimeout is how long a request may go without a byte moving
// either way before it is given up. A transfer has no limit on its whole
// length (pre-v1 #71: it had 5 minutes, so a large file on a slow link
// always failed). Tests shorten it.
var transferIdleTimeout = 60 * time.Second

// doIdle sends req with client and gives it up when no bytes move for idle:
// sending the body, waiting for the answer, or reading it. The response's
// body must be closed, which ends the watch.
func doIdle(client *http.Client, req *http.Request, idle time.Duration) (*http.Response, error) {
	ctx, cancel := context.WithCancel(req.Context())
	var idled atomic.Bool
	timer := time.AfterFunc(idle, func() {
		idled.Store(true)
		cancel()
	})
	touch := func() { timer.Reset(idle) }
	stop := func() {
		timer.Stop()
		cancel()
	}
	req = req.WithContext(ctx)
	if req.Body != nil && req.Body != http.NoBody {
		req.Body = &watchedBody{ReadCloser: req.Body, touch: touch}
	}
	resp, err := client.Do(req)
	if err != nil {
		stop()
		if idled.Load() {
			return nil, fmt.Errorf("no data moved for %s: %w", idle, err)
		}
		return nil, err
	}
	touch()
	resp.Body = &watchedBody{ReadCloser: resp.Body, touch: touch, idled: &idled, idle: idle, done: stop}
	return resp, nil
}

// watchedBody resets the watch on every read that moves bytes.
type watchedBody struct {
	io.ReadCloser
	touch func()
	idled *atomic.Bool
	idle  time.Duration
	done  func()
}

func (b *watchedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.touch()
	}
	if err != nil && err != io.EOF && b.idled != nil && b.idled.Load() {
		err = fmt.Errorf("no data moved for %s: %w", b.idle, err)
	}
	return n, err
}

func (b *watchedBody) Close() error {
	err := b.ReadCloser.Close()
	if b.done != nil {
		b.done()
	}
	return err
}
