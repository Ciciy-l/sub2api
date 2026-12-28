package repository

import (
	"context"
	"encoding/json"
	"github.com/Wei-Shaw/sub2api/internal/leyia/smartkey"
	"github.com/lib/pq"

	"github.com/Wei-Shaw/sub2api/ent/group"
	"github.com/Wei-Shaw/sub2api/internal/service"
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
