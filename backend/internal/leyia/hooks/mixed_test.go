package hooks_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/stretchr/testify/require"
)

func TestLeyiaProtocolSubmissionBoundaries(t *testing.T) {
	stop, ok := hooks.RegisterWith(broken{}, hooks.Options{Attempts: true, UpstreamBytes: true})
	require.True(t, ok)
	defer stop()
	for _, tc := range []struct {
		name         string
		mark         func(*http.Request) *http.Request
		infer, other []string
	}{
		{"anthropic", hooks.MarkAnthropic, []string{"/v1/messages?beta=true", "/proxy/v1/messages/", "/v1/projects/a/locations/b/publishers/anthropic/models/m:rawPredict", "/v1/publishers/anthropic/models/m:streamRawPredict", "/model/m/invoke", "/model/m/invoke-with-response-stream"}, []string{"/v1/messages/count_tokens", "/v1/models/m:generateContent", "/v1/responses", "/systemone", "/v1/models/m:rawPredict"}},
		{"gemini", hooks.MarkGemini, []string{"/v1beta/models/m:generateContent", "/v1beta/models/m:streamGenerateContent?alt=sse", "/v1internal:generateContent", "/v1internal:streamGenerateContent", "/v1/publishers/google/models/m:generateContent", "/v1beta/interactions", "/v1/projects/a/locations/b/interactions"}, []string{"/v1beta/models/m:countTokens", "/v1internal:countTokens", "/v1beta/cachedContents", "/v1/messages", "/v1/models", "/v1beta/models/m:generateContent/probe", "/v1beta/interactions/control"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i, path := range append(tc.infer, tc.other...) {
				ctx := newInbound().Context()
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("hello")).WithContext(ctx)
				marked := tc.mark(req)
				require.True(t, req.Body == marked.Body)
				require.Equal(t, req.Header, marked.Header)
				require.Empty(t, hooks.SnapshotFrom(ctx)) // construction is not submission
				hooks.Submitted(marked)
				s := hooks.SnapshotFrom(ctx)
				if i < len(tc.infer) {
					require.Equal(t, hooks.Snapshot{Attempts: 1, HasUpstream: true, UpstreamBytes: 5}, s, path)
				} else {
					require.Empty(t, s, path)
				}
				req.Method = http.MethodGet
				require.Same(t, req, tc.mark(req))
			}
		})
	}
}

func TestLeyiaMixedRetrySnapshot(t *testing.T) {
	for flags := 1; flags < 8; flags++ {
		opt := hooks.Options{Body: flags&1 != 0, Attempts: flags&2 != 0, UpstreamBytes: flags&4 != 0}
		stop, ok := hooks.RegisterWith(broken{}, opt)
		require.True(t, ok)
		for _, seq := range []string{"OA", "OG", "AO", "AG", "GO", "GA", "OAG", "OGA", "AOG", "AGO", "GOA", "GAO", "OGGGGGA", "AAGO", "OAGO"} {
			ctx := newInbound().Context()
			for j, code := range seq {
				build := func(path string) *http.Request {
					return httptest.NewRequest("POST", path, strings.NewReader(strings.Repeat("x", 100+j))).WithContext(ctx)
				}
				switch code {
				case 'A':
					hooks.Submitted(hooks.MarkAnthropic(build("/v1/messages")))
				case 'G':
					hooks.Submitted(hooks.MarkGemini(build("/v1beta/models/m:generateContent")))
				case 'O':
					hooks.Submitted(hooks.MarkInference(build("/v1/responses"), true))
				}
				hooks.Submitted(hooks.MarkGemini(build("/v1beta/models/m:countTokens")))
				hooks.Submitted(hooks.MarkAnthropic(build("/v1/messages/count_tokens")))
			}
			frozen := hooks.Copy(ctx, context.Background())
			hooks.Submitted(dispatch(ctx, 41))
			var want hooks.Snapshot
			if opt.Body {
				want.HasBody = true
				want.BodyBytes = 54
			}
			if opt.Attempts {
				want.Attempts = int64(len(seq))
			}
			if opt.UpstreamBytes {
				want.HasUpstream = true
				want.UpstreamBytes = int64(99 + len(seq))
			}
			require.Equal(t, want, hooks.SnapshotFrom(frozen), seq)
			require.Empty(t, hooks.SnapshotFrom(hooks.Exclude(frozen)))
		}
		stop()
	}
}

func TestMixedCompleteness(t *testing.T) {
	stop, ok := hooks.RegisterWith(broken{}, hooks.Options{Body: true, Attempts: true, UpstreamBytes: true})
	require.True(t, ok)
	defer stop()
	for _, path := range []string{"/v1/responses", "/v1/messages", "/v1beta/models/m:generateContent", "/v1internal:streamGenerateContent", "WS"} {
		for _, order := range []string{"UM", "MU", "MUM"} {
			ctx := newInbound().Context()
			for _, step := range order {
				if step == 'M' {
					hooks.Submitted(dispatch(ctx, 213))
				} else if path == "WS" {
					hooks.Invalidate(ctx)
				} else {
					hooks.Submitted(httptest.NewRequest("POST", path, nil).WithContext(ctx))
				}
			}
			require.Equal(t, hooks.Snapshot{BodyBytes: 54, HasBody: true}, hooks.SnapshotFrom(hooks.Copy(ctx, context.Background())), path, order)
		}
	}
}

func TestAuxiliaryAndUnsentRequests(t *testing.T) {
	stop, ok := hooks.RegisterWith(broken{}, hooks.Options{Attempts: true, UpstreamBytes: true})
	require.True(t, ok)
	defer stop()
	ctx := newInbound().Context()
	hooks.Submitted(dispatch(ctx, 213))
	before := hooks.IncompleteCount()
	unsent := hooks.MarkInference(httptest.NewRequest("POST", "/v1/responses", nil).WithContext(ctx), false)
	for _, path := range []string{"/v1/messages/count_tokens", "/v1beta/models/m:countTokens", "/v1/moderations"} {
		aux := httptest.NewRequest("POST", path, nil).WithContext(ctx)
		hooks.Submitted(aux)
		hooks.Unsupported(aux) // redirected probe
	}
	hooks.Submitted(httptest.NewRequest("GET", "/v1/responses", nil).WithContext(ctx))
	require.Equal(t, hooks.Snapshot{Attempts: 1, HasUpstream: true, UpstreamBytes: 213}, hooks.SnapshotFrom(ctx))
	hooks.Submitted(unsent)
	hooks.Invalidate(ctx)
	require.Empty(t, hooks.SnapshotFrom(ctx))
	require.Equal(t, before+1, hooks.IncompleteCount())
}
