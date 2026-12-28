package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// Only fixed descriptions may cross the admin API. Keep OS paths, proxy
// details and signed redirect URLs out of error envelopes and audit payloads.
func updateFailure(stage string, err error) error {
	message := map[string]string{
		"METADATA": "Could not refresh the GitHub release. Check connectivity and API rate limits.",
		"ASSET":    "No unique matching release archive and checksum file for this platform.",
		"PATH":     "Cannot resolve the installed executable.",
		"STAGING":  "Cannot create the staging directory next to the executable. Check permissions and free space.",
		"DOWNLOAD": "Release download failed. Check connectivity to GitHub release assets.",
		"CHECKSUM": "Checksum retrieval or verification failed. Do not install this archive.",
		"EXTRACT":  "Could not extract the release archive.",
		"VERIFY":   "The downloaded program did not pass platform or execution checks.",
		"INSTALL":  "Could not replace the executable. Check mount and directory permissions.",
		"RESTORE":  "Replacement and restoration failed. Inspect the on-disk backup before restarting.",
		"ROLLBACK": "Cannot restore the local backup. Check that a valid backup exists.",
	}[stage]
	switch {
	case stage == "RESTORE":
	case errors.Is(err, os.ErrPermission), errors.Is(err, syscall.EROFS):
		message += " Access denied or read-only filesystem."
	case errors.Is(err, syscall.ENOSPC):
		message += " Disk full."
	case errors.Is(err, syscall.EBUSY):
		message += " File is busy or mounted individually."
	case errors.Is(err, context.DeadlineExceeded):
		message += " Request timed out."
	}
	return infraerrors.InternalServer("UPDATE_"+stage, message).WithCause(err)
}

// Exercise the real service account and filesystem. Never chmod or rename
// either installed file during preflight. Mount info is optional on Linux.
func preflightUpdate(exePath string) (string, error) {
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/self/mountinfo"); err == nil && updateFileMounted(string(data), exePath) {
			return "", infraerrors.Conflict("UPDATE_FILE_MOUNTED", "The executable or its backup is mounted separately. Update the container image instead.")
		}
	}
	parent := filepath.Dir(exePath)
	dir, err := os.MkdirTemp(parent, ".sub2api-update-*")
	if err != nil {
		return "", updateStorageError(err)
	}
	if err = probeUpdateDirectory(parent, dir); err != nil {
		_ = os.RemoveAll(dir)
		return "", updateStorageError(err)
	}
	return dir, nil
}

func updateStorageError(err error) error {
	switch {
	case errors.Is(err, os.ErrPermission), errors.Is(err, syscall.EROFS):
		return infraerrors.Conflict("UPDATE_DIRECTORY_READ_ONLY", "The service cannot write or rename files in its install directory. Check directory permissions or a read-only mount.")
	case errors.Is(err, syscall.ENOSPC):
		return infraerrors.Conflict("UPDATE_DISK_FULL", "Insufficient space to stage the update.")
	default:
		return updateFailure("STAGING", err)
	}
}

func probeUpdateDirectory(parent, dir string) error {
	f, err := os.CreateTemp(parent, ".sub2api-probe-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer func() { _ = os.Remove(name) }()
	_, writeErr := f.WriteString("update preflight")
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	probe := filepath.Join(dir, "probe")
	if err = os.Rename(name, probe); err != nil {
		return err
	}
	if err = os.Chmod(probe, 0755); err != nil {
		return err
	}
	return os.Remove(probe)
}

func updateFileMounted(info, path string) bool {
	unescape := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\")
	for _, line := range strings.Split(info, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		mount := unescape.Replace(fields[4])
		if mount == path || mount == path+".backup" {
			return true
		}
	}
	return false
}

// Downloads may be retried once before any executable is touched. Never
// retry validation, filesystem operations, or a request that was canceled.
func releaseRead(ctx context.Context, get func() error) error {
	err := get()
	var n net.Error
	retryable := errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) || (errors.As(err, &n) && n.Timeout())
	if err == nil || ctx.Err() != nil || !retryable {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(300 * time.Millisecond):
		return get()
	}
}

func selectUpdateAssets(assets []Asset, version, platform string) (Asset, Asset, error) {
	var archive, sums Asset
	stem := "sub2api_" + version + "_" + platform
	for _, asset := range assets {
		var selected *Asset
		switch asset.Name {
		case stem + ".tar.gz", stem + ".zip":
			selected = &archive
		case "checksums.txt":
			selected = &sums
		default:
			continue
		}
		u, err := url.Parse(asset.DownloadURL)
		if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || u.Host != allowedDownloadHost || u.Path != "/"+githubRepo+"/releases/download/v"+version+"/"+asset.Name || filepath.Base(u.Path) != asset.Name || validateDownloadURL(asset.DownloadURL) != nil || selected.Name != "" || strings.ContainsAny(version, "/\\") {
			return Asset{}, Asset{}, errors.New("ambiguous or invalid release asset")
		}
		*selected = asset
	}
	if archive.Name == "" || sums.Name == "" {
		return Asset{}, Asset{}, fmt.Errorf("no compatible release found for %s or missing checksums.txt", platform)
	}
	return archive, sums, nil
}
