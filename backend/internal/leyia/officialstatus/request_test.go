package officialstatus

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"github.com/stretchr/testify/require"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"syscall"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(q *http.Request) (*http.Response, error) { return f(q) }
func reply(code int, b string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(b))}
}

const target = "https://example.invalid/?secret=private"

func TestRetryShared(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	n := 0
	late := make(chan struct{})
	done := make(chan struct{})
	r := round{provider: "google", client: &http.Client{Transport: transport(func(q *http.Request) (*http.Response, error) {
		n++
		if n == 2 {
			return reply(200, "{}"), nil
		}
		trace := httptrace.ContextClientTrace(q.Context())
		trace.TLSHandshakeStart()
		if n == 1 {
			go func() { <-late; trace.ConnectDone("tcp", "private", nil); close(done) }()
		}
		return nil, context.DeadlineExceeded
	})}}
	require.NoError(t, r.get(t.Context(), "products", target, &catalog{}))
	close(late)
	require.Error(t, r.get(t.Context(), "incidents", target, &[]incident{}))
	<-done
	require.Equal(t, 3, n)
	require.Equal(t, 2, strings.Count(buf.String(), "official_status"))
	require.Contains(t, buf.String(), "endpoint=products attempt=1 error=timeout phase=tls")
	require.NotContains(t, buf.String(), "private")
	require.NotContains(t, buf.String(), "example.invalid")
}
func TestFailurePolicy(t *testing.T) {
	require.Equal(t, 8*time.Second, client.Timeout)
	for _, err := range []error{context.Canceled, x509.UnknownAuthorityError{}, &net.DNSError{IsNotFound: true}, errors.New("protocol")} {
		_, retry := networkFailure(err)
		require.False(t, retry)
	}
	for _, err := range []error{io.ErrUnexpectedEOF, syscall.ECONNRESET, context.DeadlineExceeded} {
		_, retry := networkFailure(err)
		require.True(t, retry)
	}
	for _, res := range []*http.Response{reply(302, ""), reply(503, ""), reply(200, "broken"), reply(200, strings.Repeat("a", limit+1))} {
		n := 0
		r := round{client: &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { n++; return res, nil })}}
		require.Error(t, r.get(t.Context(), "summary", target, &summary{}))
		require.Equal(t, 1, n)
	}
	for _, budget := range []time.Duration{20 * time.Millisecond, 2 * time.Second} {
		ctx, cancel := context.WithTimeout(t.Context(), budget)
		n := 0
		r := round{client: &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { n++; return nil, context.DeadlineExceeded })}}
		require.Error(t, r.get(ctx, "summary", target, &summary{}))
		cancel()
		if budget < time.Second {
			require.Equal(t, 1, n)
		} else {
			require.Equal(t, 2, n)
		}
	}
}
func TestCooldown(t *testing.T) {
	s := &Service{ctx: t.Context(), fetch: func(ctx context.Context, _ string, last int64) (Entry, error) {
		deadline, _ := ctx.Deadline()
		if time.Until(deadline) < 14*time.Second {
			t.Error("round deadline")
		}
		return Entry{}, ErrUnavailable
	}}
	s.apply(Settings{Config: Config{Enabled: true, OpenAI: true, Interval: 300}}, true)
	start := time.Now()
	_, _ = s.snapshot(start)
	wait := func(state string) {
		require.Eventually(t, func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			x := s.slots["openai"]
			return x.cancel == nil && x.entry.State == state
		}, time.Second, time.Millisecond)
	}
	wait("failed")
	slot := s.slots["openai"]
	require.WithinDuration(t, start.Add(15*time.Second), slot.next, time.Second)
	s.fetch = func(context.Context, string, int64) (Entry, error) { return Entry{State: "ok"}, nil }
	_, _ = s.snapshot(slot.next)
	wait("ok")
	require.WithinDuration(t, time.Now().Add(300*time.Second), slot.next, time.Second)
	s.fetch = func(context.Context, string, int64) (Entry, error) { return Entry{}, ErrUnavailable }
	_, _ = s.snapshot(slot.next)
	wait("stale")
	require.WithinDuration(t, time.Now().Add(15*time.Second), slot.next, time.Second)
}

func TestTLSStallAndCancel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()
	base, ok := client.Transport.(*http.Transport)
	require.True(t, ok)
	tr := base.Clone()
	tr.TLSHandshakeTimeout = 75 * time.Millisecond
	defer tr.CloseIdleConnections()
	r := round{provider: "openai", client: &http.Client{Transport: tr, Timeout: time.Second}}
	accepted := make(chan net.Conn, 2)
	go func() {
		for range 2 {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			accepted <- c
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	require.Error(t, r.get(ctx, "summary", "https://"+ln.Addr().String(), &summary{}))
	require.True(t, r.retried)
	for range 2 {
		select {
		case c := <-accepted:
			_ = c.Close()
		case <-ctx.Done():
			t.Fatal("missing TLS attempt")
		}
	}
	calls := 0
	cancelCtx, stop := context.WithCancel(t.Context())
	defer stop()
	r = round{client: &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { calls++; stop(); return nil, syscall.ECONNRESET })}}
	require.Error(t, r.get(cancelCtx, "summary", target, &summary{}))
	require.Equal(t, 1, calls)
}
