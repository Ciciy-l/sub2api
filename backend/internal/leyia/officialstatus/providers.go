package officialstatus

import (
	"strings"
)

type grokStatus struct {
	Updated  string `json:"updated_at"`
	Products []struct {
		ID         string
		Components []component
	}
}

func (d grokStatus) parse() Entry {
	e := Entry{State: "unknown", Updated: timestamp(d.Updated)}
	if e.Updated == "" {
		return e
	}
	for _, p := range d.Products {
		if p.ID != "api" {
			continue
		}
		required := map[string]bool{"api-chat": false, "api-imagine": false, "api-voice": false, "api-tools-files-batches": false}
		var bad []string
		unknown := false
		for _, c := range p.Components {
			if c.ID == "api-console" || !strings.HasPrefix(c.ID, "api-") {
				continue
			}
			switch c.Status {
			case "available":
				required[c.ID] = true
			case "unavailable", "degraded", "partial_outage", "major_outage", "outage", "degraded_performance":
				bad = append(bad, title(c.Name))
			default:
				unknown = true
			}
		}
		if len(bad) > 0 {
			e.State = "issue"
			e.Title = title(strings.Join(bad, ", "))
			return e
		}
		for _, ok := range required {
			if !ok {
				return e
			}
		}
		if !unknown {
			e.State = "ok"
		}
		return e
	}
	return e
}
