package officialstatus

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync"
	"syscall"
	"time"
)

// One round per vendor; sequential endpoints share the same retry allowance.
type round struct {
	provider string
	checked  int64
	client   *http.Client
	retried  bool
}

func networkFailure(err error) (string, bool) {
	var cert *tls.CertificateVerificationError
	var ca x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	var dns *net.DNSError
	var ne net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled", false
	case errors.As(err, &cert) || errors.As(err, &ca) || errors.As(err, &host) || errors.As(err, &invalid):
		return "certificate", false
	case errors.As(err, &dns):
		return "dns", !dns.IsNotFound && (dns.IsTemporary || dns.IsTimeout)
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout():
		return "timeout", true
	case errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.EPIPE) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF):
		return "interrupted", true
	default:
		return "transport", false
	}
}

// Trace callbacks may arrive after Do returns. Retain only timing information.
type timing struct {
	mu                           sync.Mutex
	start                        time.Time
	phase                        string
	dns, tcp, tlsStart           time.Time
	dnsMS, tcpMS, tlsMS, firstMS int64
	reused                       bool
}

func (t *timing) trace() *httptrace.ClientTrace {
	begin := func(stage string, at *time.Time) { t.mu.Lock(); defer t.mu.Unlock(); t.phase = stage; *at = time.Now() }
	end := func(at *time.Time, ms *int64) {
		t.mu.Lock()
		defer t.mu.Unlock()
		if !at.IsZero() {
			*ms = time.Since(*at).Milliseconds()
		}
	}
	return &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { begin("dns", &t.dns) }, DNSDone: func(httptrace.DNSDoneInfo) { end(&t.dns, &t.dnsMS) },
		ConnectStart: func(string, string) { begin("tcp", &t.tcp) }, ConnectDone: func(string, string, error) { end(&t.tcp, &t.tcpMS) },
		TLSHandshakeStart: func() { begin("tls", &t.tlsStart) }, TLSHandshakeDone: func(tls.ConnectionState, error) { end(&t.tlsStart, &t.tlsMS) },
		GotConn: func(info httptrace.GotConnInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.reused = info.Reused
			t.phase = "first_byte"
		},
		GotFirstResponseByte: func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.firstMS = time.Since(t.start).Milliseconds()
			t.phase = "headers"
		},
	}
}
func (r *round) get(ctx context.Context, endpoint, url string, v any) error {
	for attempt := 1; ; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err, retry := r.try(ctx, endpoint, url, v, attempt)
		if err == nil || !retry || r.retried || ctx.Err() != nil {
			return err
		}
		r.retried = true
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
func (r *round) try(ctx context.Context, endpoint, url string, v any, attempt int) (err error, retry bool) {
	t := &timing{start: time.Now(), phase: "connect", dnsMS: -1, tcpMS: -1, tlsMS: -1, firstMS: -1}
	status, size := 0, 0
	stage, category := "", ""
	defer func() {
		if err == nil {
			return
		}
		age := int64(-1)
		if r.checked != 0 {
			age = time.Now().Unix() - r.checked
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		if stage == "" {
			stage = t.phase
		}
		if category == "" {
			category, retry = networkFailure(err)
		}
		if ctx.Err() != nil {
			category = "canceled"
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				category = "budget"
			}
			retry = false
		}
		log.Printf("leyia official_status provider=%s endpoint=%s attempt=%d error=%s phase=%s dns_ms=%d tcp_ms=%d tls_ms=%d first_ms=%d total_ms=%d reused=%t status=%d bytes=%d cache_age_s=%d", r.provider, endpoint, attempt, category, stage, t.dnsMS, t.tcpMS, t.tlsMS, t.firstMS, time.Since(t.start).Milliseconds(), t.reused, status, size, age)
	}()
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, t.trace()), http.MethodGet, url, nil)
	if err != nil {
		return err, false
	}
	req.Header.Set("Accept", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return err, false
	}
	defer func() { _ = res.Body.Close() }()
	status = res.StatusCode
	stage = "headers"
	if status != http.StatusOK {
		category = "http"
		return ErrUnavailable, false
	}
	if res.ContentLength > limit {
		category = "oversize"
		return ErrUnavailable, false
	}
	stage = "body"
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	size = len(b)
	if size > limit {
		category = "oversize"
		return ErrUnavailable, false
	}
	if err != nil {
		return err, false
	}
	stage = "decode"
	category = "json"
	if err = json.Unmarshal(b, v); err != nil {
		return err, false
	}
	return ctx.Err(), false
}
