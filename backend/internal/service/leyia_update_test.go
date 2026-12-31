//go:build unit

package service

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"syscall"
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

func TestLeyiaUpdateDirectoryPreflight(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "sub2api")
	for _, p := range []string{path, path + ".backup"} {
		require.NoError(t, os.WriteFile(p, []byte(p), 0600))
	}
	d, err := preflightUpdate(path)
	require.NoError(t, err)
	require.Equal(t, parent, filepath.Dir(d))
	require.NoError(t, os.Remove(d))
	entries, err := os.ReadDir(parent)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	for _, p := range []string{path, path + ".backup"} {
		data, e := os.ReadFile(p)
		require.NoError(t, e)
		require.Equal(t, p, string(data))
	}
	for _, cause := range []error{os.ErrPermission, syscall.EROFS, syscall.ENOSPC} {
		code, status := infraerrors.ToHTTP(updateStorageError(&os.PathError{Path: path, Err: cause, Op: "mkdir"}))
		require.Equal(t, 409, code)
		require.NotContains(t, status.Message, parent)
		if cause == syscall.ENOSPC {
			require.Equal(t, "UPDATE_DISK_FULL", status.Reason)
		} else {
			require.Equal(t, "UPDATE_DIRECTORY_READ_ONLY", status.Reason)
		}
	}
}
func TestLeyiaUpdateMountedPath(t *testing.T) {
	const info = "42 17 0:33 /app /app rw - overlay overlay rw\n43 17 0:2 /file /a\\040b/sub2api ro - ext4 /dev/x ro\n44 17 0:3 /file /app/other.backup rw - ext4 /dev/x rw"
	require.True(t, updateFileMounted(info, "/a b/sub2api"))
	require.True(t, updateFileMounted(info, "/app/other"))
	require.False(t, updateFileMounted(info, "/app/sub2api"))
}
