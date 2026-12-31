package officialstatus

import "strings"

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
			_, main := required[c.ID]
			name := title(c.Name)
			if name == "" {
				name = title(c.ID)
			}
			state := "unknown"
			switch c.Status {
			case "available":
				if main {
					required[c.ID] = true
				}
				state = "ok"
			case "unavailable", "degraded", "partial_outage", "major_outage", "outage", "degraded_performance":
				state = "issue"
				bad = append(bad, name)
			default:
				unknown = true
			}
			if main || state != "ok" {
				e.Services = append(e.Services, ServiceState{name, state})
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
