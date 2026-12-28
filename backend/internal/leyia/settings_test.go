package leyia

import (
	"context"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/leyia/hooks"
	"github.com/stretchr/testify/require"
)

func TestLeyiaConcurrentPolicy(t *testing.T) {
	s := newStore(nil, 30)
	m := controller{store: s}
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 1000 {
				hooks.Inserted(Key{ID: 1, User: 2}, hooks.Snapshot{HasBody: true, Attempts: 2})
				_ = s.retention()
			}
		}()
	}
	for i := 1; i <= 100; i++ {
		m.apply(Settings{Config: Config{Body: i%2 == 0, Attempts: i%3 == 0, Days: i}})
	}
	m.apply(Settings{Config: Config{Days: 30}})
	wg.Wait()
	require.False(t, hooks.Enabled())
	require.Nil(t, hooks.Lookup(context.Background(), []Key{{ID: 1, User: 2}}))
}
