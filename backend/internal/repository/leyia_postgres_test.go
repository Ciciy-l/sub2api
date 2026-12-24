//go:build unit

package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/leyia"
	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Only run in the disposable, isolated Docker network described in the README.
func TestLeyiaAdapterPostgres(t *testing.T) {
	if os.Getenv("LEYIA_DISPOSABLE_TEST") != "1" {
		t.Skip("disposable DB required")
	}
	const dsn = "host=leyia-pilot-pg user=postgres dbname=leyia_adapter sslmode=disable"
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	require.NoError(t, ApplyMigrations(ctx, db))
	_, err = db.ExecContext(ctx, `INSERT INTO users(id,email,password_hash) VALUES (41,'local@leyia.invalid','!'),(42,'local2@leyia.invalid','!');
 INSERT INTO accounts(id,name,platform,type,schedulable) VALUES(45,'local','openai','apikey',false);
 INSERT INTO api_keys(id,user_id,key,name) VALUES(43,41,'dummy-a','local'),(44,42,'dummy-b','local');`)
	require.NoError(t, err)
	t.Setenv("LEYIA_REQUEST_METRICS", "1")
	t.Setenv("LEYIA_METRICS_DAYS", "1")
	stop := leyia.Start(dsn)
	require.True(t, hooks.Enabled())
	repo := newUsageLogRepositoryWithSQL(nil, db)
	request := func(n int64) context.Context {
		return hooks.WithSnapshot(ctx, hooks.Snapshot{BodyBytes: n, HasBody: true})
	}
	row := func(id string, user int64) *service.UsageLog {
		return &service.UsageLog{UserID: user, APIKeyID: user + 2, AccountID: 45, Model: "demo", RequestID: id, InputTokens: 10, ActualCost: 0.01, TotalCost: 0.01, RateMultiplier: 1}
	}
	require.NoError(t, repo.CreateBestEffort(request(100), row("same", 41)))
	require.NoError(t, repo.CreateBestEffort(request(200), row("same", 42)))
	inserted, err := repo.Create(request(900), row("same", 41))
	require.NoError(t, err)
	require.False(t, inserted)
	inserted, err = repo.Create(request(0), row("new", 41))
	require.NoError(t, err)
	require.True(t, inserted)
	inserted, err = repo.createSingle(request(500), db, row("single", 41))
	require.NoError(t, err)
	require.True(t, inserted)
	inserted, err = repo.createSingle(request(1000), db, row("single", 41))
	require.NoError(t, err)
	require.False(t, inserted)
	require.NoError(t, repo.CreateBestEffort(ctx, row("no-body", 41)))
	stop()
	require.False(t, hooks.Enabled())
	var n int
	var sum float64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*),sum(actual_cost) FROM usage_logs").Scan(&n, &sum))
	require.Equal(t, 5, n)
	require.InDelta(t, .05, sum, .000001)
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM leyia.request_metrics").Scan(&n))
	require.Equal(t, 4, n)
	var mismatches int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM leyia.request_metrics m LEFT JOIN usage_logs u ON u.id=m.usage_log_id AND u.user_id=m.user_id
 WHERE u.id IS NULL OR m.request_body_bytes <> CASE WHEN u.request_id='new' THEN 0 WHEN u.request_id='single' THEN 500 WHEN u.user_id=41 THEN 100 ELSE 200 END`).Scan(&mismatches))
	require.Zero(t, mismatches)
	// A checksum mismatch must disable the extension, not the ordinary usage path.
	_, err = db.ExecContext(ctx, "UPDATE leyia.migrations SET checksum='invalid' WHERE version=1")
	require.NoError(t, err)
	defer leyia.Start(dsn)()
	require.False(t, hooks.Enabled())
	require.NoError(t, repo.CreateBestEffort(ctx, row("disabled", 41)))
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM usage_logs").Scan(&n))
	require.Equal(t, 6, n)
}

func TestLeyiaControls(t *testing.T) {
	if os.Getenv("LEYIA_DISPOSABLE_TEST") != "1" {
		t.Skip("private disposable DB only")
	}
	const dsn = "host=leyia-pilot-pg user=postgres dbname=leyia_controls sslmode=disable"
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	ctx := context.Background()
	require.NoError(t, ApplyMigrations(ctx, db))
	snapshot := func() string {
		var data string
		require.NoError(t, db.QueryRow(`SELECT jsonb_build_array(
   (SELECT jsonb_agg(to_jsonb(s) ORDER BY key) FROM public.settings s),
   (SELECT jsonb_agg(to_jsonb(c) ORDER BY table_name,ordinal_position) FROM information_schema.columns c WHERE table_schema='public'),
   (SELECT jsonb_agg(indexdef ORDER BY indexname) FROM pg_indexes WHERE schemaname='public'))::text`).Scan(&data))
		return data
	}
	before := snapshot()
	for _, env := range []string{"LEYIA_REQUEST_METRICS", "LEYIA_UPSTREAM_ATTEMPTS", "LEYIA_UPSTREAM_BYTES", "LEYIA_CLEANUP_ONLY"} {
		t.Setenv(env, "0")
	}
	stop := leyia.Start(dsn)
	defer stop()
	require.False(t, hooks.Enabled())
	v, err := leyia.ReadSettings(ctx)
	require.NoError(t, err)
	require.Zero(t, v.Revision)
	next := leyia.Config{Body: true, Days: 45}
	results := make(chan error, 2)
	for range 2 {
		go func() { _, e := leyia.SaveSettings(ctx, 0, next); results <- e }()
	}
	a, b := <-results, <-results
	require.True(t, (a == nil && b == leyia.ErrConflict) || (b == nil && a == leyia.ErrConflict))
	require.True(t, hooks.BodyEnabled())
	for _, day := range []int{0, 3651} {
		_, err = leyia.SaveSettings(ctx, 1, leyia.Config{Days: day})
		require.ErrorIs(t, err, leyia.ErrInvalid)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = leyia.SaveSettings(cancelled, 1, leyia.Config{Days: 1})
	require.Error(t, err)
	require.True(t, hooks.BodyEnabled())
	// A second connection simulates a committed update from another instance.
	_, err = db.Exec(`UPDATE leyia.settings SET revision=2,value=jsonb_set(value,'{body}','false') WHERE name='usage'`)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return !hooks.Enabled() }, 5*time.Second, 50*time.Millisecond)
	stop()
	t.Setenv("LEYIA_REQUEST_METRICS", "1")
	stop = leyia.Start(dsn)
	defer stop()
	require.False(t, hooks.Enabled())
	v, err = leyia.ReadSettings(ctx)
	require.NoError(t, err)
	require.Equal(t, 45, v.Days)
	require.EqualValues(t, 2, v.Revision)
	_, err = leyia.SaveSettings(ctx, 2, next)
	require.NoError(t, err)
	require.True(t, hooks.BodyEnabled())
	stop()
	t.Setenv("LEYIA_CLEANUP_ONLY", "1")
	stop = leyia.Start(dsn)
	defer stop()
	require.False(t, hooks.Enabled())
	_, err = leyia.SaveSettings(ctx, 3, next)
	require.ErrorIs(t, err, leyia.ErrReadOnly)
	stop()
	require.True(t, before == snapshot(), "official settings, columns or indexes changed")
	t.Log("isolated settings: initially disabled, CAS, failed save, peer refresh, restart, cleanup-only, official settings/columns/indexes unchanged")
}
