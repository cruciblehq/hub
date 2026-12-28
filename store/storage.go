package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xos"
)

// Archive file extension.
const archiveExtension = ".tar.zst"

// Returns the directory path for storing the archive of the release at version.
//
// The path follows the pattern: {archiveRoot}/{namespace}/{resource}/{version}
func (s *SQLStore) archiveDirectoryPath(namespace, resource, version string) string {
	return filepath.Join(s.archiveRoot, namespace, resource, version)
}

// Returns the final path for an archive file based on its digest.
//
// The path follows the pattern: {archiveDir}/{digest}.tar.zst
func (s *SQLStore) archiveFinalPath(namespace, resource, version, digest string) string {
	archiveDir := s.archiveDirectoryPath(namespace, resource, version)
	return filepath.Join(archiveDir, fmt.Sprintf("%s%s", digest, archiveExtension))
}

// Writes an archive to a temporary file in the archive root and calculates
// its SHA-256 digest.
//
// Returns the temporary file, the digest, and the size in bytes. The caller
// must commit the file with [SQLStore.moveArchiveFile] or abort it. Fails with
// [ErrReceiveArchive] and the cause when the copy fails, so
// the caller can tell a failed read of archiveReader apart.
func (s *SQLStore) receiveArchiveFile(archiveReader io.Reader) (tmp *xos.AtomicFile, digest string, size int64, err error) {
	tmp, err = xos.CreateAtomic(s.archiveRoot, xos.DefaultFileMode)
	if err != nil {
		return nil, "", 0, crex.Wrap(ErrReceiveArchive, err)
	}

	hasher := sha256.New()
	size, err = io.Copy(io.MultiWriter(tmp, hasher), archiveReader)
	if err != nil {
		tmp.Abort()
		return nil, "", 0, crex.Wrapf(ErrReceiveArchive, crex.Explain(err), "the archive could not be copied into %s", s.archiveRoot)
	}
	digest = fmt.Sprintf("sha256:%s", hex.EncodeToString(hasher.Sum(nil)))
	return tmp, digest, size, nil
}

// Moves a temporary archive file to path, creating its directory.
//
// On failure, the temporary file is removed and directories left empty are
// pruned.
func (s *SQLStore) moveArchiveFile(tmp *xos.AtomicFile, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), xos.DefaultDirMode); err != nil {
		tmp.Abort()
		return crex.From(crex.Explain(err)).
			Reason("directory %s could not be created", filepath.Dir(path)).
			Err()
	}
	if err := tmp.Commit(path); err != nil {
		xos.RemoveEmptyParents(filepath.Dir(path), s.archiveRoot)
		return err
	}
	return nil
}

// Removes an archive file and then prunes now-empty parent directories.
//
// Parent pruning stops at the configured archive root.
func (s *SQLStore) removeArchiveFileAndParents(path string) error {
	if path == "" {
		return nil
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be removed", path).
			Err()
	}

	return xos.RemoveEmptyParents(filepath.Dir(path), s.archiveRoot)
}

// Removes archive files that are not referenced by any stored release.
//
// This is run on startup to recover space from stale files left by older
// server versions or interrupted operations.
func (s *SQLStore) pruneArchiveFiles(ctx context.Context) error {
	if err := os.MkdirAll(s.archiveRoot, xos.DefaultDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("directory %s could not be created", s.archiveRoot).
			Err()
	}

	used, err := listArchivePaths(ctx, s.db)
	if err != nil {
		return err
	}

	var dirs []string
	err = filepath.WalkDir(s.archiveRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		return s.removeOrphanArchiveFile(ctx, path, d.Name(), used)
	})
	if err != nil {
		return crex.From(crex.Explain(err)).
			Reason("the archive directory %s could not be walked", s.archiveRoot).
			Err()
	}

	s.removeArchiveDirs(dirs)
	return nil
}

// Removes the file at path if it is an archive or a temporary file that no
// stored release uses.
func (s *SQLStore) removeOrphanArchiveFile(ctx context.Context, path, name string, used map[string]struct{}) error {
	if !strings.HasSuffix(path, archiveExtension) && !strings.HasPrefix(name, xos.TempPrefix) {
		return nil
	}
	if _, ok := used[path]; ok {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be removed", path).
			Err()
	}
	slog.InfoContext(ctx, "orphan archive file removed", "path", path)
	return nil
}

// Removes the directories below the archive root that are empty, deepest
// first. Directories that are not empty stay.
func (s *SQLStore) removeArchiveDirs(dirs []string) {
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, dir := range dirs {
		if filepath.Clean(dir) == filepath.Clean(s.archiveRoot) {
			continue
		}
		_ = os.Remove(dir)
	}
}
