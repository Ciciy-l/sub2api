package repository

import (
	"context"
	"database/sql"
	"encoding/json"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/group"
	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Load only the configured candidates. The interactive catalogue also counts
// accounts across the entire site, which is too expensive for gateway traffic.
func (r *groupRepository) SmartGroups(ctx context.Context, ids []int64) (map[int64]*service.Group, error) {
	rows, err := r.client.Group.Query().Where(group.IDIn(ids...), group.StatusEQ(service.StatusActive)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]*service.Group, len(rows))
	for _, row := range rows {
		out[row.ID] = groupEntityToService(row)
	}
	return out, nil
}

// A smart key must never exist without its policy. Use the same Ent transaction
// for the ordinary credential row and the extension's two child tables.
func (r *apiKeyRepository) CreateSmart(ctx context.Context, k *service.APIKey, p smartkey.Policy) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	scoped := &apiKeyRepository{client: client}
	if err = scoped.Create(ctx, k); err != nil {
		return err
	}
	groups := p.Groups
	p.Groups = nil
	p.Revision = 1
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	result, err := client.ExecContext(ctx, `INSERT INTO leyia.smart_keys(key_id,user_id,enabled,revision,policy)
 SELECT $1,$2,true,1,$3::jsonb FROM leyia.settings WHERE name='smart_keys' AND (value->>'enabled')::boolean FOR SHARE`, k.ID, k.UserID, string(raw))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return smartkey.ErrUnavailable
	}
	if _, err = client.ExecContext(ctx, `INSERT INTO leyia.smart_key_groups(key_id,group_id) SELECT $1,unnest($2::bigint[])`, k.ID, pq.Array(groups)); err != nil {
		return err
	}
	if receipt, ok := smartkey.ReceiptFrom(ctx); ok {
		// The key, policy and receipt either commit together or all roll back.
		result, err := client.ExecContext(ctx, `INSERT INTO leyia.smart_creations(user_id,request_id,body_hash,key_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, k.UserID, receipt.ID, receipt.Hash, k.ID)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return smartkey.ErrConflict
		}
	}
	return tx.Commit()
}

// Serialize with smartkey.SaveChecked. The membership check must be a separate
// statement AFTER the key lock: the first statement may have waited for a PUT
// that committed a newer binding or enabled a new policy.
func (r *apiKeyRepository) updateUserBinding(ctx context.Context, key *service.APIKey, fields service.APIKeyUpdateFields) error {
	if tx := dbent.TxFromContext(ctx); tx != nil {
		return r.writeLockedBinding(ctx, tx.Client(), key, fields)
	}
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = r.writeLockedBinding(dbent.NewTxContext(ctx, tx), tx.Client(), key, fields); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *apiKeyRepository) writeLockedBinding(ctx context.Context, c *dbent.Client, key *service.APIKey, fields service.APIKeyUpdateFields) error {
	read := func(query string, args []any, dest ...any) error {
		rows, err := c.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		if !rows.Next() {
			if err = rows.Err(); err != nil {
				return err
			}
			return sql.ErrNoRows
		}
		return rows.Scan(dest...)
	}
	var current int64
	err := read(`SELECT COALESCE(group_id,0) FROM public.api_keys WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL FOR UPDATE`, []any{key.ID, key.UserID}, &current)
	if err == sql.ErrNoRows {
		return service.ErrAPIKeyNotFound
	}
	if err != nil {
		return err
	}
	conflict := infraerrors.Conflict("SMART_PRIMARY_LOCKED", "Binding or policy changed. Reload the key and edit its smart policy.")
	if current != *fields.ExpectedUserGroup || key.GroupID == nil {
		return conflict
	}
	fields.ExpectedUserGroup = nil
	// Legacy forms echo the original group even for a rename. Only after
	// locking and matching the owner and binding may we treat it as omitted.
	if *key.GroupID == current {
		fields.GroupID = false
		return r.updateFields(ctx, key, fields)
	}
	unavailable := infraerrors.ServiceUnavailable("SMART_BINDING_UNAVAILABLE", "Cannot verify smart key membership. No changes were saved. Retry the group change later.")
	var table, ledger bool
	if err = read(`SELECT to_regclass('leyia.smart_keys') IS NOT NULL,to_regclass('leyia.migrations') IS NOT NULL`, nil, &table, &ledger); err != nil {
		return unavailable
	}
	if table {
		var enabled bool
		err = read(`SELECT enabled FROM leyia.smart_keys WHERE key_id=$1 FOR SHARE`, []any{key.ID}, &enabled)
		if err != nil && err != sql.ErrNoRows {
			return unavailable
		}
		// Any enabled policy blocks a real move through the ordinary form.
		if enabled {
			return conflict
		}
	} else if ledger {
		var installed bool
		if err = read(`SELECT EXISTS(SELECT FROM leyia.migrations WHERE version=5)`, nil, &installed); err != nil {
			return unavailable
		}
		if installed {
			return unavailable
		}
	}
	return r.updateFields(ctx, key, fields)
}
