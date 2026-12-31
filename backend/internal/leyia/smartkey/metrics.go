package smartkey

import (
	"context"
	"log"
	"time"
)

type metrics struct {
	at      time.Time
	byModel map[bucket]Metric
}

// Only the background worker reads historical traffic. No prompts, API secrets or
// per-user observations are loaded into the shared ranking snapshot.
const metricSQL = `WITH traffic AS (
 SELECT group_id, coalesce(nullif(requested_model,''),model) model,created_at,true ok,
 first_token_ms ttft,case when output_tokens>0 and duration_ms>coalesce(first_token_ms,0) then
 least(5000,1000.0*output_tokens/(duration_ms-coalesce(first_token_ms,0))) end tps
 FROM public.usage_logs WHERE created_at>=now()-interval '1 hour' AND group_id IS NOT NULL
 UNION ALL
 SELECT group_id,coalesce(nullif(requested_model,''),model),created_at,false,NULL,NULL
 FROM public.ops_error_logs WHERE created_at>=now()-interval '1 hour' AND group_id IS NOT NULL
 AND NOT is_business_limited AND NOT is_count_tokens AND status_code>=400 AND error_owner<>'client'
 AND (status_code>=500 OR upstream_status_code IN (429,529))
), samples AS (SELECT *,created_at>=now()-interval '5 minutes' recent FROM traffic WHERE model<>'' AND length(model)<=160)
SELECT group_id,model,count(*) FILTER(WHERE ok), count(*) FILTER(WHERE NOT ok),
 coalesce(avg(ttft),0),coalesce(avg(tps),0),
 count(*) FILTER(WHERE ok AND recent),count(*) FILTER(WHERE NOT ok AND recent),
 coalesce(avg(ttft) FILTER(WHERE recent),0),coalesce(avg(tps) FILTER(WHERE recent),0)
 FROM samples GROUP BY group_id,model ORDER BY count(*) DESC LIMIT 20000`

func (e *Engine) aggregate(parent context.Context) {
	s := e.current.Load()
	if s == nil || !s.Enabled || len(s.keys) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 1800*time.Millisecond)
	defer cancel()
	rows, err := e.db.QueryContext(ctx, metricSQL)
	if err != nil {
		log.Printf("leyia smart: aggregate unavailable (%T)", err)
		return
	}
	defer func() { _ = rows.Close() }()
	next := &metrics{time.Now(), map[bucket]Metric{}}
	for rows.Next() {
		var b bucket
		var hour, recent Metric
		if err = rows.Scan(&b.group, &b.model, &hour.Good, &hour.Bad, &hour.FirstMS, &hour.TPS, &recent.Good, &recent.Bad, &recent.FirstMS, &recent.TPS); err != nil {
			return
		}
		if recent.Good+recent.Bad >= 5 {
			next.byModel[b] = recent
		} else {
			next.byModel[b] = hour
		}
	}
	if rows.Err() == nil {
		e.stats.Store(next)
	}
}

type Event struct {
	// Set only for explicit conversation identifiers. Never exposed to clients.
	Conversation string `json:"-"`
	From         int64  `json:"from,omitempty"`
	// Selection and completion may straddle a policy change. Keep the
	// selected policy's duration and revision local to this request.
	stickyTTL      time.Duration
	policyRevision int64

	User     int64     `json:"-"`
	Key      int64     `json:"-"`
	Ref      string    `json:"-"`
	Session  string    `json:"-"`
	Time     time.Time `json:"time"`
	Model    string    `json:"model"`
	Strategy string    `json:"strategy"`
	Reason   string    `json:"reason"`
	Group    int64     `json:"group"`
	Rate     float64   `json:"rate"`
	Saving   *float64  `json:"saving"`
	Status   int       `json:"status"`
}

// Select checks capacity in order. A candidate may be skipped only before any
// upstream I/O. There is intentionally no second call to the gateway handler.
func (e *Engine) Select(p Policy, ev Event, all []Candidate, ready func(int64) bool) (Event, error) {
	now := time.Now()
	m := e.stats.Load()
	var base *Candidate
	for i, c := range all {
		if m != nil && now.Sub(m.at) < time.Minute {
			all[i].Metric = m.byModel[bucket{c.ID, ev.Model}]
		}
		if c.ID == p.Primary {
			base = &all[i]
		}
	}
	if !p.Sticky {
		ev.Session = ""
	}
	pin := e.pinned(ev.Session, p.Revision, now)
	ranked := Rank(p, all, pin)
	for i, c := range ranked {
		b := bucket{c.ID, ev.Model}
		if !e.admit(b, now) || !ready(c.ID) {
			continue
		}
		ev.policyRevision = p.Revision
		ev.stickyTTL = time.Duration(p.stickyMinutes()) * time.Minute
		ev.Group = c.ID
		ev.Rate = c.Rate
		ev.Strategy = p.Strategy
		ev.Reason = p.Strategy
		if i > 0 {
			ev.Reason = "failover"
		} else if c.ID == pin {
			ev.Reason = "sticky"
		} else if c.Metric.Good+c.Metric.Bad == 0 && p.Strategy != "cost" {
			ev.Reason = "cold"
		}
		if base != nil && base.Price > 0 {
			saving := 1 - c.Price/base.Price
			ev.Saving = &saving
		}
		return ev, nil
	}
	return Event{}, ErrNoRoute
}

func (e *Engine) Finish(ev Event, status int) {
	ev.Status = status
	e.observe(ev, time.Now())
	ev.Session = ""
	if status < 200 || status >= 300 {
		ev.Conversation = ""
	}
	select {
	case e.events <- ev:
	default:
	}
}

func (e *Engine) record(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case v := <-e.events:
			c, stop := context.WithTimeout(ctx, 500*time.Millisecond)
			_, err := e.db.ExecContext(c, `INSERT INTO leyia.routing_logs(user_id,key_id,group_id,model,strategy,reason,status,effective_rate,request_ref,relative_saving,session_tag) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''))`, v.User, v.Key, v.Group, v.Model, v.Strategy, v.Reason, v.Status, v.Rate, v.Ref, v.Saving, v.Conversation)
			stop()
			if err != nil && ctx.Err() == nil {
				log.Printf("leyia smart: log unavailable (%T)", err)
			}
		}
	}
}

type Share struct {
	Group int64 `json:"group"`
	Count int   `json:"count"`
}
type Report struct {
	Recent   []Event  `json:"recent"`
	Shares   []Share  `json:"shares"`
	Savings  *float64 `json:"savings"`
	Compared int      `json:"compared"`
}

func (e *Engine) Report(ctx context.Context, user, key int64) (Report, error) {
	r := Report{Recent: []Event{}, Shares: []Share{}}
	rows, err := e.db.QueryContext(ctx, `SELECT group_id,count(*),sum(relative_saving) FILTER (WHERE status BETWEEN 200 AND 299),count(relative_saving) FILTER(WHERE status BETWEEN 200 AND 299) FROM leyia.routing_logs WHERE user_id=$1 AND key_id=$2 AND created_at>=now()-interval '24 hours' GROUP BY group_id ORDER BY count(*) DESC`, user, key)
	if err != nil {
		return r, err
	}
	defer func() { _ = rows.Close() }()
	total := 0.0
	for rows.Next() {
		var s Share
		var saved *float64
		var n int
		if err = rows.Scan(&s.Group, &s.Count, &saved, &n); err != nil {
			return r, err
		}
		r.Shares = append(r.Shares, s)
		if saved != nil {
			total += *saved
			r.Compared += n
		}
	}
	if err = rows.Err(); err != nil {
		return r, err
	}
	if r.Compared > 0 {
		total /= float64(r.Compared)
		r.Savings = &total
	}
	// Keep the response at 30 rows, but include the last success preceding
	// that page for each of its conversations. The owner/time index bounds
	// both scans. A single snapshot avoids races with new completions.
	list, err := e.db.QueryContext(ctx, `WITH recent AS MATERIALIZED (
 SELECT id,group_id,created_at,model,strategy,reason,status,effective_rate,relative_saving,session_tag
 FROM leyia.routing_logs WHERE user_id=$1 AND key_id=$2 AND created_at>=now()-interval '24 hours'
 ORDER BY created_at DESC,id DESC LIMIT 30
), prior AS (
 SELECT DISTINCT ON (l.session_tag,l.model) l.id,l.group_id,l.created_at,l.model,l.strategy,l.reason,l.status,l.effective_rate,l.relative_saving,l.session_tag
 FROM leyia.routing_logs l
 WHERE l.user_id=$1 AND l.key_id=$2 AND l.created_at>=now()-interval '24 hours'
 AND l.status BETWEEN 200 AND 299 AND l.session_tag IS NOT NULL
 AND (l.created_at,l.id)<(SELECT created_at,id FROM recent ORDER BY created_at,id LIMIT 1)
 AND (l.session_tag,l.model) IN (SELECT session_tag,model FROM recent WHERE session_tag IS NOT NULL AND status BETWEEN 200 AND 299)
 ORDER BY l.session_tag,l.model,l.created_at DESC,l.id DESC
)
SELECT group_id,created_at,model,strategy,reason,status,effective_rate,relative_saving,COALESCE(session_tag,'')
FROM (SELECT * FROM recent UNION ALL SELECT * FROM prior) AS history ORDER BY created_at DESC,id DESC`, user, key)
	if err != nil {
		return r, err
	}
	defer func() { _ = list.Close() }()
	for list.Next() {
		var v Event
		if err = list.Scan(&v.Group, &v.Time, &v.Model, &v.Strategy, &v.Reason, &v.Status, &v.Rate, &v.Saving, &v.Conversation); err != nil {
			return r, err
		}
		r.Recent = append(r.Recent, v)
	}
	markChanges(r.Recent)
	r.Recent = r.Recent[:min(len(r.Recent), 30)]
	return r, list.Err()
}

// Rows are newest first, scoped to one owner and one key. Only completed
// successes with an explicit conversation can establish or change a group.
func markChanges(events []Event) {
	type stream struct{ tag, model string }
	last := make(map[stream]int64)
	for i := len(events) - 1; i >= 0; i-- {
		v := &events[i]
		tag := v.Conversation
		v.Conversation = ""
		if tag == "" || v.Status < 200 || v.Status >= 300 {
			continue
		}
		k := stream{tag, v.Model}
		if prev := last[k]; prev != 0 && prev != v.Group {
			v.From = prev
		}
		last[k] = v.Group
	}
}
