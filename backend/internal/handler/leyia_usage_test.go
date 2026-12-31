//go:build unit

package handler

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/stretchr/testify/require"
)

type leyiaProbe struct{}

func (leyiaProbe) TryRecord(hooks.Key, hooks.Snapshot)                            {}
func (leyiaProbe) Lookup(context.Context, []hooks.Key) map[hooks.Key]hooks.Fields { return nil }
func TestLeyiaUsageSnapshot(t *testing.T) {
	stop, ok := hooks.Register(leyiaProbe{})
	require.True(t, ok)
	defer stop()
	v := hooks.Snapshot{HasBody: true, BodyBytes: 83}
	type unneeded struct{}
	parent, cancel := context.WithCancel(hooks.WithSnapshot(context.WithValue(context.Background(), unneeded{}, "ignored"), v))
	defer cancel()
	called := false
	task, _ := wrapUsageRecordTaskContext(parent, func(ctx context.Context) {
		called = true
		require.Equal(t, v, hooks.SnapshotFrom(ctx))
		require.Nil(t, ctx.Value(unneeded{}))
		require.NoError(t, ctx.Err())
	})
	cancel()
	task(context.Background())
	require.True(t, called)
}

func TestLeyiaWSTurnHandoff(t *testing.T) {
	stop, ok := hooks.Register(leyiaProbe{})
	require.True(t, ok)
	defer stop()
	ctx := context.Background()
	var tasks []func(context.Context)
	for _, size := range []int{83, 122, 0, 317} {
		parent := hooks.WithTurnBody(ctx, size)
		task, _ := wrapUsageRecordTaskContext(parent, func(c context.Context) {
			s := hooks.SnapshotFrom(c)
			require.Equal(t, size > 0, s.HasBody)
			require.Equal(t, int64(size), s.BodyBytes)
		})
		tasks = append(tasks, task)
		ctx = parent
	}
	for i := len(tasks) - 1; i >= 0; i-- {
		tasks[i](context.Background())
	}
}
