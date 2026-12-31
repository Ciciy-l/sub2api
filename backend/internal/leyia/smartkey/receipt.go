package smartkey

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
)

type Receipt struct {
	ID   string
	Hash []byte
}
type receiptKey struct{}

func WithReceipt(ctx context.Context, r Receipt) context.Context {
	return context.WithValue(ctx, receiptKey{}, r)
}
func ReceiptFrom(ctx context.Context) (Receipt, bool) {
	r, ok := ctx.Value(receiptKey{}).(Receipt)
	return r, ok
}

// A deleted key leaves a tombstone: replay must not reissue it.
func (e *Engine) Created(ctx context.Context, user int64, r Receipt) (int64, error) {
	if e == nil || e.db == nil {
		return 0, ErrUnavailable
	}
	var id int64
	var hash []byte
	var active bool
	err := e.db.QueryRowContext(ctx, `SELECT r.key_id,r.body_hash,exists(SELECT 1 FROM public.api_keys k WHERE k.user_id=r.user_id AND k.id=r.key_id AND k.deleted_at IS NULL) FROM leyia.smart_creations r WHERE r.user_id=$1 AND r.request_id=$2`, user, r.ID).Scan(&id, &hash, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !active || (r.Hash != nil && !bytes.Equal(hash, r.Hash)) {
		return 0, ErrConflict
	}
	return id, nil
}
