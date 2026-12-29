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

type component struct{ ID, Name, Status string }
type summary struct {
	Page struct {
		Updated string `json:"updated_at"`
	}
	Components []component
	Incidents  []struct {
		Name, Status string
		Updated      string `json:"updated_at"`
		Components   []component
	}
}

func (d summary) parse(names []string) Entry {
	e := Entry{State: "unknown", Updated: timestamp(d.Page.Updated)}
	ids := map[string]bool{}
	var bad []string
	normal := 0
	for _, name := range names {
		for _, c := range d.Components {
			if c.Name != name || c.ID == "" {
				continue
			}
			ids[c.ID] = true
			switch c.Status {
			case "operational":
				normal++
			case "degraded_performance", "partial_outage", "major_outage":
				bad = append(bad, name)
			}
			break
		}
	}
	for _, x := range d.Incidents {
		switch x.Status {
		case "investigating", "identified", "monitoring":
			for _, c := range x.Components {
				if ids[c.ID] {
					return Entry{State: "issue", Title: title(x.Name), Updated: timestamp(x.Updated)}
				}
			}
		}
	}
	if len(bad) > 0 {
		e.State = "issue"
		e.Title = strings.Join(bad, ", ")
	} else if normal == len(names) && len(ids) == len(names) {
		e.State = "ok"
	}
	return e
}

type product struct{ ID, Title string }
type catalog struct{ Products []product }
type incident struct {
	End, Modified string
	Description   string                  `json:"external_desc"`
	Products      []product               `json:"affected_products"`
	Latest        struct{ Status string } `json:"most_recent_update"`
}

func google(p catalog, list []incident) Entry {
	const key = "Z0FZJAMvEB4j3NbCJs6B"
	found := false
	for _, x := range p.Products {
		if x.ID == key && x.Title == "Vertex Gemini API" {
			found = true
		}
	}
	if !found || len(list) == 0 {
		return Entry{State: "unknown"}
	}
	e := Entry{State: "quiet"}
	for _, x := range list {
		if x.End != "" || x.Latest.Status == "AVAILABLE" {
			continue
		}
		if len(x.Products) == 0 {
			e.State = "unknown"
		}
		for _, a := range x.Products {
			if a.ID == key {
				return Entry{State: "issue", Title: title(x.Description), Updated: timestamp(x.Modified)}
			}
		}
	}
	return e
}

type flash struct {
	Data struct {
		Page struct {
			Components []struct {
				ID   string `json:"component_id"`
				Name string
			}
		}
		Changes []struct {
			Status, Title string
			Resolved      string   `json:"resolved_at"`
			IDs           []string `json:"component_ids"`
			Components    []struct {
				ID string `json:"component_id"`
			} `json:"components"`
			AffectedComponents []struct {
				ID string `json:"component_id"`
			} `json:"affected_components"`
		} `json:"active_changes"`
	}
}

func deepSeekTargetAPI(name string) bool {
	n := strings.ToLower(name)
	return (strings.Contains(n, "v4 pro") || strings.Contains(n, "v4.1 flash")) &&
		strings.Contains(n, "api") && !strings.Contains(n, "search") && !strings.Contains(n, "fetch")
}

func (d flash) parse() Entry {
	ids := map[string]bool{}
	for _, c := range d.Data.Page.Components {
		if c.ID != "" {
			ids[c.ID] = deepSeekTargetAPI(c.Name)
		}
	}
	hasAPI := false
	for _, api := range ids {
		hasAPI = hasAPI || api
	}
	if !hasAPI || d.Data.Changes == nil {
		return Entry{State: "unknown"}
	}
	e := Entry{State: "quiet"}
	for _, x := range d.Data.Changes {
		if x.Status == "resolved" || x.Status == "recovered" || timestamp(x.Resolved) != "" {
			continue
		}
		for _, c := range x.Components {
			x.IDs = append(x.IDs, c.ID)
		}
		for _, c := range x.AffectedComponents {
			x.IDs = append(x.IDs, c.ID)
		}
		if len(x.IDs) == 0 {
			e.State = "unknown"
		}
		for _, id := range x.IDs {
			api, known := ids[id]
			if !known {
				e.State = "unknown"
			}
			if api {
				switch x.Status {
				case "investigating", "identified", "monitoring":
					return Entry{State: "issue", Title: title(x.Title)}
				default:
					e.State = "unknown"
				}
			}
		}
	}
	return e
}
