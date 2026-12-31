package officialstatus

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
)

const limit = 3 << 20

var client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{TLSHandshakeTimeout: 8 * time.Second, MaxResponseHeaderBytes: 64 << 10, IdleConnTimeout: 30 * time.Second}}

func fetch(ctx context.Context, k string, checked int64) (Entry, error) {
	r := round{provider: k, checked: checked, client: client}
	switch k {
	case "openai", "claude":
		url := "https://status.openai.com/api/v2/summary.json"
		names := []string{"Chat Completions", "Responses", "Images", "Codex API", "Embeddings"}
		if k == "claude" {
			url = "https://status.claude.com/api/v2/summary.json"
			names = []string{"Claude API (api.anthropic.com)"}
		}
		var d summary
		if err := r.get(ctx, "summary", url, &d); err != nil {
			return Entry{}, err
		}
		return d.parse(names), nil
	case "google":
		var p catalog
		var incidents []incident
		if err := r.get(ctx, "products", "https://status.cloud.google.com/products.json", &p); err != nil {
			return Entry{}, err
		}
		if err := r.get(ctx, "incidents", "https://status.cloud.google.com/incidents.json", &incidents); err != nil {
			return Entry{}, err
		}
		return google(p, incidents), nil
	case "grok":
		var d grokStatus
		if err := r.get(ctx, "api_status", "https://status.x.ai/api/status", &d); err != nil {
			return Entry{}, err
		}
		return d.parse(), nil
	case "deepseek":
		var d flash
		if err := r.get(ctx, "active", "https://status.deepseek.com/api/status-page/6410630422455/summary/active", &d); err != nil {
			return Entry{}, err
		}
		return d.parse(), nil
	}
	return Entry{}, errors.New("unsupported provider")
}
func timestamp(s string) string {
	if _, err := time.Parse(time.RFC3339, s); err != nil {
		return ""
	}
	return s
}
func title(s string) string {
	if strings.ContainsAny(s, "<>") {
		return ""
	}
	r := []rune(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return -1
		}
		return c
	}, s))
	return string(r[:min(len(r), 160)])
}
