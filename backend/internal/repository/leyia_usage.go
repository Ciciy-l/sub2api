package repository

import (
	"context"
	"database/sql"
	"log"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

type usageObservation struct {
	owner, apiKey int64
	snapshot      hooks.Snapshot
}

// Carry only the typed snapshot and stable identifiers across the queue. There
// is no later reference to the mutable log, args offsets, or request context.
func newObservation(ctx context.Context, row *service.UsageLog) *usageObservation {
	if !hooks.Enabled() || row.RequestID == "" {
		return nil
	}
	s := hooks.SnapshotFrom(ctx)
	if !s.Present() {
		return nil
	}
	return &usageObservation{row.UserID, row.APIKeyID, s}
}
func (o *usageObservation) inserted(id int64) {
	if o != nil {
		hooks.Inserted(hooks.Key{ID: id, User: o.owner}, o.snapshot)
	}
}

// PostgreSQL RETURNING exposes only new rows on ON CONFLICT DO NOTHING.
// Rows are correlated by the unique pair, never their return order. The caller
// already chose the first row of each pair while building the SQL arguments.
func insertObserved(ctx context.Context, db sqlExecutor, query string, args []any, batch []usageLogInsertPrepared) error {
	type identity struct {
		request string
		api     int64
	}
	var pending map[identity]*usageObservation
	for _, p := range batch {
		o := p.observation
		if o == nil || p.requestID == "" {
			continue
		}
		if pending == nil {
			pending = make(map[identity]*usageObservation)
		}
		pending[identity{p.requestID, o.apiKey}] = o
	}
	if len(pending) == 0 {
		_, err := db.ExecContext(ctx, query, args...)
		return err
	}
	rows, err := db.QueryContext(ctx, query+" RETURNING id,user_id,api_key_id,request_id", args...)
	if err != nil {
		hooks.Unconfirmed(len(pending))
		return err
	}
	defer func() { _ = rows.Close() }() // Iteration errors are checked via rows.Err().
	type confirmed struct {
		id  int64
		obs *usageObservation
	}
	accepted := make([]confirmed, 0, len(pending))
	for rows.Next() {
		var id, user, api int64
		var req sql.NullString
		if rows.Scan(&id, &user, &api, &req) != nil {
			hooks.Unconfirmed(1)
			log.Print("leyia: skipped unrecognized usage result")
			continue
		}
		if o := pending[identity{req.String, api}]; req.Valid && o != nil && o.owner == user {
			accepted = append(accepted, confirmed{id, o})
		}
	}
	// Drain the statement before notifying any observer. Never propagate a
	// telemetry error back into the primary retry path.
	if err := rows.Err(); err != nil {
		hooks.Unconfirmed(len(pending))
		return err
	}
	for _, a := range accepted {
		a.obs.inserted(a.id)
	}
	return nil
}
