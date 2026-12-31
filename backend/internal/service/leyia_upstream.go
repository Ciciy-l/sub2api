package service

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
)

// The service owns the protocol. Only its outgoing inference requests may
// participate in the request-scoped collector. An unrelated service can use
// the same repository client or URL without acquiring an inference mark.
type leyiaUpstream struct {
	HTTPUpstream
	mark func(*http.Request) *http.Request
}

func leyiaAnthropicUpstream(next HTTPUpstream) HTTPUpstream {
	if next == nil {
		return nil
	}
	return &leyiaUpstream{next, hooks.MarkAnthropic}
}

func leyiaGeminiUpstream(next HTTPUpstream) HTTPUpstream {
	if next == nil {
		return nil
	}
	return &leyiaUpstream{next, hooks.MarkGemini}
}

// Mark only. Repository validation or connection-pool acquisition can still
// reject a request before the HTTP client handoff. That must not count.
func (u *leyiaUpstream) Do(req *http.Request, proxy string, id int64, limit int) (*http.Response, error) {
	return u.HTTPUpstream.Do(u.mark(req), proxy, id, limit)
}
func (u *leyiaUpstream) DoWithTLS(req *http.Request, proxy string, id int64, limit int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	return u.HTTPUpstream.DoWithTLS(u.mark(req), proxy, id, limit, profile)
}
