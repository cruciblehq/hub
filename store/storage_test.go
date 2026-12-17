package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/cruciblehq/crux/registry"
)

func newStoreForTest(t *testing.T) (*SQLStore, *sql.DB, context.Context) {
	t.Helper()

	ctx := context.Background()
	root := t.TempDir()
	dbPath := filepath.Join(root, "hub.db")
	archiveRoot := filepath.Join(root, "archives")

	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate", dbPath))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	s, err := New(ctx, db, archiveRoot, nil)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}

	if _, err := s.CreateNamespace(ctx, "crucible", registry.NamespaceInfo{}); err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	if _, err := s.CreateResource(ctx, "crucible", "machine-default", registry.ResourceInfo{Type: "machine"}); err != nil {
		t.Fatalf("create resource: %v", err)
	}

	return s, db, ctx
}

func TestCreateReleaseKeepsFirstBuild(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	if _, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.1.0", registry.ReleaseInfo{}, machinePackage(t, "0.1.0")); err != nil {
		t.Fatalf("first create: %v", err)
	}
	first, err := getArchivePath(ctx, s.db, "crucible", "machine-default", "0.1.0")
	if err != nil {
		t.Fatalf("archive path: %v", err)
	}

	_, err = s.CreateRelease(ctx, "crucible", "machine-default", "0.1.0", registry.ReleaseInfo{}, otherMachineBuild(t, "0.1.0"))
	assertCode(t, err, registry.ErrorCodeReleaseExists)

	if _, err := os.Stat(first); err != nil {
		t.Errorf("first archive: stat = %v, want it kept", err)
	}
	entries, err := os.ReadDir(filepath.Dir(first))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("archive directory holds %d files, want only the first build", len(entries))
	}
}

func TestRemoveReleaseRemovesArchiveFile(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	if _, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.1.0", registry.ReleaseInfo{}, machinePackage(t, "0.1.0")); err != nil {
		t.Fatalf("create: %v", err)
	}
	path, err := getArchivePath(ctx, s.db, "crucible", "machine-default", "0.1.0")
	if err != nil {
		t.Fatalf("archive path: %v", err)
	}

	if err := s.RemoveRelease(ctx, "crucible", "machine-default", "0.1.0"); err != nil {
		t.Fatalf("remove release: %v", err)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected archive to be removed after remove, stat err=%v", err)
	}
}

func TestStartupCleanupRemovesOrphanArchiveFiles(t *testing.T) {
	s, db, ctx := newStoreForTest(t)

	if _, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.1.0", registry.ReleaseInfo{}, machinePackage(t, "0.1.0")); err != nil {
		t.Fatalf("create: %v", err)
	}
	path, err := getArchivePath(ctx, s.db, "crucible", "machine-default", "0.1.0")
	if err != nil {
		t.Fatalf("archive path: %v", err)
	}

	if err := removeRelease(ctx, s.db, "crucible", "machine-default", "0.1.0"); err != nil {
		t.Fatalf("raw remove release: %v", err)
	}

	reopened, err := New(ctx, db, s.archiveRoot, nil)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	_ = reopened

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected orphan archive to be removed on startup, stat err=%v", err)
	}
}
