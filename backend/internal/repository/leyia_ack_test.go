//go:build unit

package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// Test-only PostgreSQL driver. Let the actual INSERT finish, then lose its
// acknowledgement exactly once. No changes to repository SQL or retry code.
type reviewConnector struct {
	driver.Connector
	lost int
}

func (w *reviewConnector) Connect(ctx context.Context) (driver.Conn, error) {
	c, e := w.Connector.Connect(ctx)
	return &reviewConn{c, w}, e
}

type reviewConn struct {
	driver.Conn
	w *reviewConnector
}

func (c *reviewConn) Prepare(q string) (driver.Stmt, error) {
	s, e := c.Conn.Prepare(q)
	if e != nil {
		return nil, e
	}
	return &reviewStmt{s, c.w, strings.Contains(q, "WITH input")}, nil
}

type reviewStmt struct {
	driver.Stmt
	w     *reviewConnector
	batch bool
}

func (s *reviewStmt) Exec(v []driver.Value) (driver.Result, error) {
	r, e := s.Stmt.Exec(v)
	if e == nil && s.batch && s.w.lost == 0 {
		s.w.lost++
		return nil, io.ErrUnexpectedEOF
	}
	return r, e
}
func (s *reviewStmt) Query(v []driver.Value) (driver.Rows, error) {
	r, e := s.Stmt.Query(v)
	if e != nil || !s.batch {
		return r, e
	}
	return &reviewRows{r, s.w}, nil
}

type reviewRows struct {
	driver.Rows
	w *reviewConnector
}

func (r *reviewRows) Next(v []driver.Value) error {
	e := r.Rows.Next(v)
	if e == io.EOF && r.w.lost == 0 {
		r.w.lost++
		return io.ErrUnexpectedEOF
	}
	return e
}
func TestReviewDroppedAck(t *testing.T) {
	if os.Getenv("LEYIA_DISPOSABLE_TEST") != "1" {
		t.Skip()
	}
	const dsn = "host=leyia-pilot-pg user=postgres dbname=leyia_ack sslmode=disable"
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	ctx := context.Background()
	require.NoError(t, ApplyMigrations(ctx, db))
	_, err = db.Exec("INSERT INTO users(id,email,password_hash) VALUES(41,'ack@leyia.invalid','!'); INSERT INTO accounts(id,name,platform,type,schedulable) VALUES(45,'local','openai','apikey',false);INSERT INTO api_keys(id,user_id,key,name) VALUES(43,41,'fake-a','local')")
	require.NoError(t, err)
	for _, enabled := range []bool{false, true} {
		_, err = db.Exec("DELETE FROM usage_logs")
		require.NoError(t, err)
		base, err := pq.NewConnector(dsn)
		require.NoError(t, err)
		w := &reviewConnector{base, 0}
		wire := sql.OpenDB(w)
		wire.SetMaxOpenConns(1)
		data := observedRows{}
		stop := func() {}
		if enabled {
			var ok bool
			stop, ok = hooks.Register(data)
			require.True(t, ok)
		}
		var batch []usageLogBestEffortRequest
		for _, key := range []string{"client:one", "client:two", ""} {
			l := &service.UsageLog{UserID: 41, APIKeyID: 43, AccountID: 45, Model: "fixture", RequestID: key, InputTokens: 1, ActualCost: 0.01, TotalCost: 0.01, RateMultiplier: 1}
			p := prepareUsageLogInsert(l)
			p.observation = newObservation(hooks.WithSnapshot(ctx, hooks.Snapshot{HasBody: true, BodyBytes: 10}), l)
			batch = append(batch, usageLogBestEffortRequest{prepared: p, apiKeyID: 43, resultCh: make(chan error, 1)})
		}
		repo := &usageLogRepository{}
		before := hooks.UnknownCount()
		repo.flushBestEffortBatch(wire, batch)
		for _, v := range batch {
			require.NoError(t, <-v.resultCh)
		}
		_ = wire.Close()
		stop()
		var named, empty int
		require.NoError(t, db.QueryRow("SELECT count(request_id),count(*) FILTER (WHERE request_id IS NULL) FROM usage_logs").Scan(&named, &empty))
		t.Logf("enabled=%v injected=%d named_rows=%d null_id_rows=%d extension_calls=%d", enabled, w.lost, named, empty, len(data))
		require.Equal(t, 1, w.lost)
		require.Equal(t, 2, named)
		require.Equal(t, 2, empty) // Baseline also replays the unkeyed row after an ambiguous acknowledgement.
		require.Empty(t, data)
		if enabled {
			require.Equal(t, uint64(2), hooks.UnknownCount()-before)
		} else {
			require.Equal(t, before, hooks.UnknownCount())
		}
	}
}
