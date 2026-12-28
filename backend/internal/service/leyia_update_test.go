//go:build unit

package service

import (
	"context"
	"io"
	"os"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestLeyiaReleaseAssets(t *testing.T) {
	version := "0.2.34-leyia.12"
	asset := func(n string) Asset {
		return Asset{Name: n, DownloadURL: "https://github.com/" + githubRepo + "/releases/download/v" + version + "/" + n}
	}
	archive := asset("sub2api_" + version + "_linux_amd64.tar.gz")
	sum := asset("checksums.txt")
	selected, _, err := selectUpdateAssets([]Asset{asset("release-notes.md"), archive, asset(archive.Name + ".sig"), sum}, version, "linux_amd64")
	require.NoError(t, err)
	require.Equal(t, archive, selected)
	wrong := archive
	wrong.DownloadURL = "https://github.com/other/repo/releases/download/v1/" + archive.Name
	for _, bad := range [][]Asset{{archive}, {sum}, {archive, sum, sum}, {archive, archive, sum}, {wrong, sum}, {asset(archive.Name + ".sig"), sum}} {
		_, _, err = selectUpdateAssets(bad, version, "linux_amd64")
		require.Error(t, err)
	}
}
func TestLeyiaUpdateReadRetry(t *testing.T) {
	calls := 0
	err := releaseRead(context.Background(), func() error {
		calls++
		if calls == 1 {
			return io.ErrUnexpectedEOF
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 2, calls)
	calls = 0
	err = releaseRead(context.Background(), func() error { calls++; return os.ErrPermission })
	require.ErrorIs(t, err, os.ErrPermission)
	require.Equal(t, 1, calls)
	_, status := infraerrors.ToHTTP(updateFailure("STAGING", &os.PathError{Op: "mkdir", Path: "private-dir", Err: err}))
	require.Equal(t, "UPDATE_STAGING", status.Reason)
	require.NotContains(t, status.Message, "private-dir")
}
