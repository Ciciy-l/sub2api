//go:build unit

package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestLeyiaThirdToFourthStable(t *testing.T) {
	cache := &updateServiceCacheStub{}
	client := &updateServiceGitHubClientStub{release: &GitHubRelease{TagName: "v0.2.32-leyia.4"}}
	for _, current := range []string{"0.2.32-leyia.3", "0.2.32-leyia.4"} {
		svc := NewUpdateService(cache, client, current, "release")
		info, err := svc.CheckUpdate(context.Background(), true)
		require.NoError(t, err)
		require.Equal(t, "Ciciy-l/sub2api", client.latestRepo)
		require.Equal(t, "0.2.32-leyia.4", info.LatestVersion)
		require.Equal(t, current == "0.2.32-leyia.3", info.HasUpdate)
		cached, err := svc.CheckUpdate(context.Background(), false)
		require.NoError(t, err)
		require.Equal(t, info.HasUpdate, cached.HasUpdate)
	}
}
