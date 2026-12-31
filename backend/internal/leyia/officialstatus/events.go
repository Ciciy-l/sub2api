package officialstatus

import (
	"slices"
	"strings"
	"time"
)

type ServiceState struct {
	Name  string `json:"name"`
	State string `json:"state"`
}
type Progress struct {
	At    string `json:"at,omitempty"`
	Stage string `json:"stage,omitempty"`
	Text  string `json:"text,omitempty"`
}
type Event struct {
	Title    string     `json:"title"`
	Affected []string   `json:"affected"`
	Stage    string     `json:"stage,omitempty"`
	Started  string     `json:"started,omitempty"`
	Updated  string     `json:"updated,omitempty"`
	Updates  []Progress `json:"updates,omitempty"`
}

func active(s string) bool {
	switch s {
	case "investigating", "identified", "monitoring":
		return true
	}
	return false
}
func seconds(n int64) string {
	if n <= 0 || n > 253402300799 {
		return ""
	}
	return time.Unix(n, 0).UTC().Format(time.RFC3339)
}
func (v *Event) progress(at, stage, body string) {
	at = timestamp(at)
	body = title(strings.TrimSpace(body))
	if at == "" || (stage == "" && body == "") {
		return
	}
	v.Updates = append(v.Updates, Progress{at, stage, body})
}
func (e *Entry) affected(ev Event) {
	e.State = "issue"
	for i, s := range e.Services {
		if slices.Contains(ev.Affected, s.Name) {
			e.Services[i].State = "issue"
		}
	}
	ev.Title = title(strings.TrimSpace(ev.Title))
	if ev.Title == "" || len(ev.Affected) == 0 || len(e.Events) >= 12 {
		return
	}
	slices.SortStableFunc(ev.Updates, func(a, b Progress) int {
		t, _ := time.Parse(time.RFC3339, a.At)
		u, _ := time.Parse(time.RFC3339, b.At)
		return t.Compare(u)
	})
	ev.Updates = slices.Compact(ev.Updates)
	if len(ev.Updates) > 12 {
		ev.Updates = ev.Updates[len(ev.Updates)-12:]
	}
	if ev.Updated == "" && len(ev.Updates) > 0 {
		ev.Updated = ev.Updates[len(ev.Updates)-1].At
	}
	if len(e.Events) == 0 {
		e.Title = ev.Title
		e.Updated = ev.Updated
	}
	e.Events = append(e.Events, ev)
}
func (e *Entry) uncertain() {
	if e.State != "issue" {
		e.State = "unknown"
	}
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
		Started      string `json:"started_at"`
		Resolved     string `json:"resolved_at"`
		Components   []component
		Updates      []struct {
			Status, Body string
			At           string `json:"display_at"`
			Created      string `json:"created_at"`
		} `json:"incident_updates"`
	}
}

func (d summary) parse(names []string) Entry {
	e := Entry{State: "ok", Updated: timestamp(d.Page.Updated)}
	ids := map[string]string{}
	var bad []string
	for _, name := range names {
		state := "unknown"
		for _, c := range d.Components {
			if c.Name != name || c.ID == "" || ids[c.ID] != "" {
				continue
			}
			ids[c.ID] = name
			switch c.Status {
			case "operational":
				state = "ok"
			case "degraded_performance", "partial_outage", "major_outage":
				state = "issue"
				bad = append(bad, name)
				e.State = "issue"
			}
			break
		}
		if state == "unknown" {
			e.uncertain()
		}
		e.Services = append(e.Services, ServiceState{name, state})
	}
	for _, x := range d.Incidents {
		if x.Resolved != "" || !active(x.Status) {
			continue
		}
		ev := Event{Title: x.Name, Stage: x.Status, Started: timestamp(x.Started), Updated: timestamp(x.Updated)}
		for _, c := range x.Components {
			if name := ids[c.ID]; name != "" && !slices.Contains(ev.Affected, name) {
				ev.Affected = append(ev.Affected, name)
			}
		}
		// incident.io can omit component links. A provider-wide notice alone cannot identify a target.
		if len(ev.Affected) == 0 {
			continue
		}
		for _, u := range x.Updates {
			if active(u.Status) {
				at := timestamp(u.At)
				if at == "" {
					at = u.Created
				}
				ev.progress(at, u.Status, u.Body)
			}
		}
		e.affected(ev)
	}
	if e.Title == "" {
		e.Title = title(strings.Join(bad, ", "))
	}
	return e
}

type product struct{ ID, Title string }
type catalog struct{ Products []product }
type cloudUpdate struct{ Status, When, Text string }
type incident struct {
	Begin, End, Modified string
	Description          string      `json:"external_desc"`
	Products             []product   `json:"affected_products"`
	Latest               cloudUpdate `json:"most_recent_update"`
	Updates              []cloudUpdate
}

func cloudStage(s string) string {
	switch s {
	case "SERVICE_DISRUPTION", "SERVICE_OUTAGE", "SERVICE_INFORMATION":
		return s
	}
	return ""
}
func google(p catalog, list []incident) Entry {
	const key = "Z0FZJAMvEB4j3NbCJs6B"
	const name = "Vertex Gemini API"
	if !slices.Contains(p.Products, product{key, name}) || len(list) == 0 {
		return Entry{State: "unknown"}
	}
	e := Entry{State: "quiet"}
	for _, x := range list {
		if x.End != "" || x.Latest.Status == "AVAILABLE" {
			continue
		}
		if len(x.Products) == 0 {
			e.uncertain()
		}
		for _, a := range x.Products {
			if a.ID != key {
				continue
			}
			if (x.Latest.Status != "" && cloudStage(x.Latest.Status) == "") || (x.Latest.Status == "" && x.Description != "") {
				e.uncertain()
				break
			}
			ev := Event{Title: x.Description, Stage: cloudStage(x.Latest.Status), Started: timestamp(x.Begin), Updated: timestamp(x.Modified), Affected: []string{name}}
			for _, u := range x.Updates {
				if s := cloudStage(u.Status); s != "" {
					ev.progress(u.When, s, u.Text)
				}
			}
			if len(ev.Updates) == 0 && ev.Stage != "" {
				ev.progress(x.Latest.When, ev.Stage, x.Latest.Text)
			}
			e.affected(ev)
			break
		}
	}
	e.Services = []ServiceState{{name, e.State}}
	return e
}

type ref struct {
	ID string `json:"component_id"`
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
			Type, Status, Title string
			Resolved            string   `json:"resolved_at"`
			Start               int64    `json:"start_at_seconds"`
			Close               int64    `json:"close_at_seconds"`
			IDs                 []string `json:"component_ids"`
			Components          []ref    `json:"components"`
			AffectedComponents  []ref    `json:"affected_components"`
			Updates             []struct {
				At                  int64 `json:"at_seconds"`
				Status, Description string
			}
		} `json:"active_changes"`
	}
}

func deepSeekTargetAPI(name string) bool {
	n := strings.ToLower(name)
	return (strings.Contains(n, "v4 pro") || strings.Contains(n, "v4.1 flash")) && strings.Contains(n, "api") && !strings.Contains(n, "search") && !strings.Contains(n, "fetch")
}
func (d flash) parse() Entry {
	ids := map[string]string{}
	e := Entry{State: "quiet"}
	for _, c := range d.Data.Page.Components {
		if c.ID == "" {
			continue
		}
		ids[c.ID] = ""
		if deepSeekTargetAPI(c.Name) && title(c.Name) != "" {
			ids[c.ID] = title(c.Name)
			e.Services = append(e.Services, ServiceState{ids[c.ID], "quiet"})
		}
	}
	if len(e.Services) == 0 || d.Data.Changes == nil {
		return Entry{State: "unknown"}
	}
	for _, x := range d.Data.Changes {
		if x.Status == "resolved" || x.Status == "recovered" || x.Close > 0 || timestamp(x.Resolved) != "" {
			continue
		}
		if x.Type != "" && x.Type != "incident" {
			continue
		}
		ev := Event{Title: x.Title, Stage: x.Status, Started: seconds(x.Start)}
		links := slices.Clone(x.IDs)
		for _, l := range [][]ref{x.Components, x.AffectedComponents} {
			for _, c := range l {
				links = append(links, c.ID)
			}
		}
		if len(links) == 0 {
			e.uncertain()
		}
		for _, id := range links {
			name, known := ids[id]
			if !known {
				e.uncertain()
			}
			if name != "" && !slices.Contains(ev.Affected, name) {
				ev.Affected = append(ev.Affected, name)
			}
		}
		if len(ev.Affected) == 0 {
			continue
		}
		if !active(x.Status) {
			e.uncertain()
			continue
		}
		for _, u := range x.Updates {
			if active(u.Status) {
				ev.progress(seconds(u.At), u.Status, u.Description)
			}
		}
		e.affected(ev)
	}
	if e.State == "unknown" {
		for i := range e.Services {
			e.Services[i].State = "unknown"
		}
	}
	return e
}
