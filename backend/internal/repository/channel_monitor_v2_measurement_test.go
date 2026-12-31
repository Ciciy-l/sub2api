package repository

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestChannelMonitorV2MeasuredZeros(t *testing.T) {
	a := newMetricAccumulator()
	empty := a.metric(60, false)
	require.False(t, empty.HasCacheSample)
	require.False(t, empty.HasRequests)
	a.addFact(channelMonitorV2Fact{Success: 1, Input: 1})
	first := a.metric(60, false)
	require.True(t, first.HasRequests)
	require.True(t, first.HasCacheSample)
	require.Zero(t, first.CacheRate)
	a.addFact(channelMonitorV2Fact{Success: 8, Errors: 1, CacheRead: 99})
	m := a.metric(60, false)
	applyIgnoredErrors(&m, 1)
	require.Zero(t, m.ErrorRate)
	require.InDelta(t, .9, m.SuccessRate, .0001)
	require.InDelta(t, .99, m.CacheRate, .0001)
}
