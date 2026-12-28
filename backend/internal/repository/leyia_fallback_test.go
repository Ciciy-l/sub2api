//go:build unit

package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type observedRows map[hooks.Key]int64

func (s observedRows) TryRecord(k hooks.Key, v hooks.Snapshot)                        { s[k] = v.BodyBytes }
func (s observedRows) Lookup(context.Context, []hooks.Key) map[hooks.Key]hooks.Fields { return nil }
func TestLeyiaFallback(t *testing.T) {
	db, m, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { m.ExpectClose(); require.NoError(t, db.Close()) }()
	samples := observedRows{}
	stop, ok := hooks.Register(samples)
	require.True(t, ok)
	defer stop()
	l := &service.UsageLog{UserID: 2, APIKeyID: 3, RequestID: "a"}
	p := prepareUsageLogInsert(l)
	p.observation = newObservation(hooks.WithSnapshot(context.Background(), hooks.Snapshot{BodyBytes: 37, HasBody: true}), l)
	ch := make(chan error, 2)
	req := usageLogBestEffortRequest{prepared: p, apiKeyID: 3, resultCh: ch}
	m.ExpectQuery("WITH input").WillReturnError(errors.New("synthetic batch failure"))
	m.ExpectQuery("INSERT INTO usage_logs.*RETURNING").WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "api_key_id", "request_id"}).AddRow(1, 2, 3, "a"))
	other := req
	other.prepared.observation = &usageObservation{2, 3, hooks.Snapshot{HasBody: true, BodyBytes: 99}}
	r := &usageLogRepository{}
	r.flushBestEffortBatch(db, []usageLogBestEffortRequest{req, other})
	require.NoError(t, <-ch)
	require.NoError(t, <-ch)
	require.Equal(t, observedRows{{ID: 1, User: 2}: 37}, samples)
	require.NoError(t, m.ExpectationsWereMet())
}

func TestLeyiaReturningAndExec(t *testing.T) {
	db, m, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { m.ExpectClose(); require.NoError(t, db.Close()) }()
	ctx := context.Background()
	samples := observedRows{}
	stop, ok := hooks.Register(samples)
	require.True(t, ok)
	defer stop()
	query := "INSERT INTO usage_logs DEFAULT VALUES"
	m.ExpectExec(query + "$").WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, insertObserved(ctx, db, query, nil, nil))
	batch := []usageLogInsertPrepared{{requestID: "a", observation: &usageObservation{2, 3, hooks.Snapshot{BodyBytes: 16, HasBody: true}}}, {requestID: "a", observation: &usageObservation{4, 5, hooks.Snapshot{BodyBytes: 22, HasBody: true}}}}
	rows := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"id", "user_id", "api_key_id", "request_id"}) }
	m.ExpectQuery(query + " RETURNING").WillReturnRows(rows().AddRow(11, 4, 5, "a").AddRow(12, 2, 3, "a").AddRow(13, 2, 5, "a").AddRow(14, 4, 5, sql.NullString{}))
	require.NoError(t, insertObserved(ctx, db, query, nil, batch))
	require.Equal(t, observedRows{{ID: 11, User: 4}: 22, {ID: 12, User: 2}: 16}, samples)
	clear(samples)
	m.ExpectQuery(query + " RETURNING").WillReturnRows(rows())
	require.NoError(t, insertObserved(ctx, db, query, nil, batch))
	require.Empty(t, samples)
	m.ExpectQuery(query + " RETURNING").WillReturnRows(rows().AddRow(11, 4, 5, "a").AddRow(12, 2, 3, "a").RowError(1, errors.New("interrupted statement")))
	require.Error(t, insertObserved(ctx, db, query, nil, batch))
	require.Empty(t, samples)
	require.NoError(t, m.ExpectationsWereMet())
}
