package hooks_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/stretchr/testify/require"
)

type broken struct{}

func (broken) TryRecord(hooks.Key, hooks.Snapshot)                            { panic("not available") }
func (broken) Lookup(context.Context, []hooks.Key) map[hooks.Key]hooks.Fields { panic("not available") }

func TestLeyiaLifecycleAndBody(t *testing.T) {
	require.False(t, hooks.Enabled())
	req := httptest.NewRequest("POST", "/v1/responses", nil)
	hooks.ObserveBody(req, 1, nil)
	require.False(t, hooks.SnapshotFrom(req.Context()).HasBody)
	stop, ok := hooks.Register(broken{})
	require.True(t, ok)
	defer stop()
	_, ok = hooks.Register(broken{})
	require.False(t, ok)
	for _, route := range []string{"/v1/chat/completions", "/v1/responses", "/v1/images"} {
		body := []byte("{\"input\":\"一\n二\"}")
		var zipped bytes.Buffer
		z := gzip.NewWriter(&zipped)
		_, err := z.Write(body)
		require.NoError(t, err)
		require.NoError(t, z.Close())
		req = httptest.NewRequest("POST", route, &zipped)
		req.Header.Set("Content-Encoding", "gzip")
		req.ContentLength = -1
		normalized, err := httputil.ReadLenientJSONRequestBodyWithPrealloc(req, 1<<20)
		require.NoError(t, err)
		require.NotEqual(t, len(body), len(normalized))
		hooks.ObserveBody(req, len(normalized), nil)
		ctx := hooks.Copy(req.Context(), context.Background())
		if route == "/v1/images" {
			require.False(t, hooks.SnapshotFrom(ctx).HasBody)
			continue
		}
		require.Equal(t, hooks.Snapshot{BodyBytes: int64(len(body)), HasBody: true}, hooks.SnapshotFrom(ctx))
		require.False(t, hooks.SnapshotFrom(hooks.Exclude(ctx)).HasBody)
		key := hooks.Key{ID: 11, User: 4}
		hooks.Inserted(key, hooks.SnapshotFrom(ctx))
		require.Empty(t, hooks.Lookup(ctx, []hooks.Key{key}))
	}
	stop()
	require.False(t, hooks.Enabled())
	stop2, ok := hooks.Register(broken{})
	require.True(t, ok)
	defer stop2()
	stop()
	require.True(t, hooks.Enabled())
}

func TestLeyiaProtocolReads(t *testing.T) {
	stop, ok := hooks.Register(broken{})
	require.True(t, ok)
	defer stop()
	for _, route := range []string{"/v1/chat/completions", "/responses", "/v1/responses/compact", "/backend-api/codex/responses", "/backend-api/codex/responses/compact", "/v1/messages", "/antigravity/v1/messages", "/v1beta/models/gemini:generateContent", "/v1beta/models/gemini:streamGenerateContent", "/antigravity/v1beta/models/gemini:generateContent", "/v1beta/interactions", "/v1beta/cachedContents", "/embeddings", "/v1/images/generations", "/images/edits", "/v1/videos/generations", "/tts", "/v1/stt", "/v1/systemone", "/v1/web_search", "/alpha/search"} {
		t.Run(route, func(t *testing.T) {
			for _, preread := range []bool{false, true} {
				raw := []byte("--form\r\n中文\x00\xff\r\n--form--\r\n")
				r := httptest.NewRequest("POST", route, bytes.NewReader(raw))
				r.ContentLength = -1
				if preread {
					r.Body = httputil.NewPrereadBody(raw)
				}
				b, err := httputil.ReadRequestBodyWithPrealloc(r)
				require.NoError(t, err)
				require.Equal(t, raw, b)
				hooks.ObserveBody(r, 9, nil)
				require.Equal(t, int64(len(raw)), hooks.SnapshotFrom(r.Context()).BodyBytes)
			}
		})
	}
	for _, path := range []string{"/foreign/responses", "/api/v1/messages", "/v1/responses/input_tokens", "/v1/messages/count_tokens", "/v1/files", "/v1beta/models/m:countTokens", "/v1/images/batches", "/images/edits/async", "/v1/realtime"} {
		req := httptest.NewRequest("POST", path, nil)
		hooks.ObserveBody(req, 44, nil)
		require.Empty(t, hooks.SnapshotFrom(req.Context()), path)
	}
	req := httptest.NewRequest("POST", "/v1/messages", bytes.NewBufferString("bad"))
	req.Header.Set("Content-Encoding", "gzip")
	_, err := httputil.ReadRequestBodyWithPrealloc(req)
	require.Error(t, err)
	require.Empty(t, hooks.SnapshotFrom(req.Context()))
}
