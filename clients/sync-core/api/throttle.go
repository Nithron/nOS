package api

import (
	"context"
	"io"
	"net/http"
	"sync/atomic"

	"golang.org/x/time/rate"
)

// Throttle holds every transfer that goes through it, uploads and downloads
// together, to a number of KB per second (pre-v1 #80: the bandwidth limit
// was a setting that did nothing). Zero is no limit. SetLimit applies to
// transfers under way.
type Throttle struct {
	limiter atomic.Pointer[rate.Limiter] // nil: no limit
}

// NewThrottle makes a throttle of kbps KB/s (0: no limit).
func NewThrottle(kbps int) *Throttle {
	t := &Throttle{}
	t.SetLimit(kbps)
	return t
}

// SetLimit changes the limit to kbps KB/s (0 or less: no limit).
func (t *Throttle) SetLimit(kbps int) {
	if kbps <= 0 {
		t.limiter.Store(nil)
		return
	}
	bytesPerSec := kbps * 1024
	if l := t.limiter.Load(); l != nil {
		l.SetLimit(rate.Limit(bytesPerSec))
		l.SetBurst(bytesPerSec)
		return
	}
	t.limiter.Store(rate.NewLimiter(rate.Limit(bytesPerSec), bytesPerSec))
}

// Limit is the limit in KB/s (0: none).
func (t *Throttle) Limit() int {
	if l := t.limiter.Load(); l != nil {
		return int(l.Limit()) / 1024
	}
	return 0
}

// Wrap returns a transport whose request and response bodies go through
// the throttle.
func (t *Throttle) Wrap(base http.RoundTripper) http.RoundTripper {
	return &throttledTransport{base: base, t: t}
}

type throttledTransport struct {
	base http.RoundTripper
	t    *Throttle
}

func (tt *throttledTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	if req.Body != nil && req.Body != http.NoBody {
		// A RoundTripper doesn't change the caller's request: a copy.
		r2 := req.Clone(ctx)
		r2.Body = tt.t.reader(ctx, req.Body)
		if req.GetBody != nil {
			r2.GetBody = func() (io.ReadCloser, error) {
				b, err := req.GetBody()
				if err != nil {
					return nil, err
				}
				return tt.t.reader(ctx, b), nil
			}
		}
		req = r2
	}
	resp, err := tt.base.RoundTrip(req)
	if resp != nil && resp.Body != nil {
		resp.Body = tt.t.reader(ctx, resp.Body)
	}
	return resp, err
}

// reader reads r within the throttle's budget, as long as ctx lasts.
func (t *Throttle) reader(ctx context.Context, r io.ReadCloser) io.ReadCloser {
	return &throttledReader{ctx: ctx, r: r, t: t}
}

type throttledReader struct {
	ctx context.Context
	r   io.ReadCloser
	t   *Throttle
}

func (tr *throttledReader) Read(p []byte) (int, error) {
	l := tr.t.limiter.Load()
	if l == nil {
		return tr.r.Read(p)
	}
	if b := l.Burst(); len(p) > b { // WaitN refuses more than the burst
		p = p[:b]
	}
	n, err := tr.r.Read(p)
	if n > 0 {
		if werr := l.WaitN(tr.ctx, n); werr != nil && err == nil {
			err = werr
		}
	}
	return n, err
}

func (tr *throttledReader) Close() error { return tr.r.Close() }
