package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/registry"
)

func insertTestRelease(t *testing.T, ctx context.Context, db *sql.DB, version, path string) {
	t.Helper()
	rel := registry.Release{
		Namespace: "crucible",
		Resource:  "machine-default",
		Version:   version,
		Size:      3,
		Digest:    "sha256:abc",
	}
	if err := insertRelease(ctx, db, rel, path); err != nil {
		t.Fatal(err)
	}
}

func TestInsertNamespace(t *testing.T) {
	_, db, ctx := newStoreForTest(t)

	if _, err := insertNamespace(ctx, db, "acme", registry.NamespaceInfo{Description: "d"}); err != nil {
		t.Fatalf("insertNamespace() = %v, want nil", err)
	}
	ns, err := getNamespace(ctx, db, "acme")
	if err != nil {
		t.Fatalf("getNamespace() = %v, want nil", err)
	}
	if ns.Description != "d" || ns.ResourceCount != 0 {
		t.Errorf("namespace = %+v, want description d and no resources", ns)
	}
}

func TestInsertNamespaceExists(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := insertNamespace(ctx, db, "crucible", registry.NamespaceInfo{}); err == nil {
		t.Error("insertNamespace() = nil, want an error")
	}
}

func TestGetNamespaceNotFound(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := getNamespace(ctx, db, "missing"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("getNamespace() = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestUpdateNamespaceStatement(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	ns, err := updateNamespace(ctx, db, "crucible", registry.NamespaceUpdate{Description: "new"})
	if err != nil {
		t.Fatalf("updateNamespace() = %v, want nil", err)
	}
	if ns.Description != "new" || ns.ResourceCount != 1 {
		t.Errorf("namespace = %+v, want description new and 1 resource", ns)
	}
}

func TestUpdateNamespaceNotFound(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := updateNamespace(ctx, db, "missing", registry.NamespaceUpdate{}); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("updateNamespace() = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestDeleteNamespace(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := insertNamespace(ctx, db, "acme", registry.NamespaceInfo{}); err != nil {
		t.Fatal(err)
	}

	if err := deleteNamespace(ctx, db, "acme"); err != nil {
		t.Fatalf("deleteNamespace() = %v, want nil", err)
	}
	if _, err := getNamespace(ctx, db, "acme"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("getNamespace() after deletion = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestDeleteNamespaceStatementWithResources(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if err := deleteNamespace(ctx, db, "crucible"); err == nil {
		t.Error("deleteNamespace() = nil, want an error")
	}
}

func TestInsertResource(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	info := registry.ResourceInfo{
		Type:        "service",
		Description: "d",
	}
	if _, err := insertResource(ctx, db, "crucible", "shop", info); err != nil {
		t.Fatalf("insertResource() = %v, want nil", err)
	}

	res, err := getResource(ctx, db, "crucible", "shop")
	if err != nil {
		t.Fatalf("getResource() = %v, want nil", err)
	}
	if res.Type != "service" || res.Description != "d" || res.LatestVersion != nil {
		t.Errorf("resource = %+v, want type service, description d, and no latest version", res)
	}
}

func TestGetResourceNotFound(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := getResource(ctx, db, "crucible", "missing"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("getResource() = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestUpdateResource(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	res, err := updateResource(ctx, db, "crucible", "machine-default", registry.ResourceUpdate{Description: "new"})
	if err != nil {
		t.Fatalf("updateResource() = %v, want nil", err)
	}
	if res.Description != "new" {
		t.Errorf("Description = %q, want %q", res.Description, "new")
	}
}

func TestUpdateResourceNotFound(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := updateResource(ctx, db, "crucible", "missing", registry.ResourceUpdate{}); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("updateResource() = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestDeleteResource(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if err := deleteResource(ctx, db, "crucible", "machine-default"); err != nil {
		t.Fatalf("deleteResource() = %v, want nil", err)
	}
	if _, err := getResource(ctx, db, "crucible", "machine-default"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("getResource() after deletion = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestDeleteResourceStatementWithReleases(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	insertTestRelease(t, ctx, db, "1.0.0", "/archives/a")
	if err := deleteResource(ctx, db, "crucible", "machine-default"); err == nil {
		t.Error("deleteResource() = nil, want an error")
	}
}

func TestInsertRelease(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	insertTestRelease(t, ctx, db, "1.0.0", "/archives/a")

	rel, err := getRelease(ctx, db, "crucible", "machine-default", "1.0.0")
	if err != nil {
		t.Fatalf("getRelease() = %v, want nil", err)
	}
	if rel.Namespace != "crucible" || rel.Resource != "machine-default" || rel.Digest != "sha256:abc" || rel.Size != 3 || rel.Public {
		t.Errorf("release = %+v, want the inserted private release", rel)
	}
}

func TestGetReleaseNotFound(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := getRelease(ctx, db, "crucible", "machine-default", "9.9.9"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("getRelease() = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestGetArchivePath(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	insertTestRelease(t, ctx, db, "1.0.0", "/archives/a")

	path, err := getArchivePath(ctx, db, "crucible", "machine-default", "1.0.0")
	if err != nil {
		t.Fatalf("getArchivePath() = %v, want nil", err)
	}
	if path != "/archives/a" {
		t.Errorf("getArchivePath() = %q, want %q", path, "/archives/a")
	}
}

func TestGetArchivePathNotFound(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := getArchivePath(ctx, db, "crucible", "machine-default", "9.9.9"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("getArchivePath() = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestMakePublicKeepsHighestVersion(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	insertTestRelease(t, ctx, db, "1.0.0", "/archives/a")
	insertTestRelease(t, ctx, db, "2.0.0", "/archives/b")

	if err := makePublic(ctx, db, "crucible", "machine-default", "2.0.0"); err != nil {
		t.Fatalf("makePublic(2.0.0) = %v, want nil", err)
	}
	if err := makePublic(ctx, db, "crucible", "machine-default", "1.0.0"); err != nil {
		t.Fatalf("makePublic(1.0.0) = %v, want nil", err)
	}

	res, err := getResource(ctx, db, "crucible", "machine-default")
	if err != nil {
		t.Fatal(err)
	}
	if res.LatestVersion == nil || *res.LatestVersion != "2.0.0" {
		t.Errorf("LatestVersion = %v, want 2.0.0", res.LatestVersion)
	}
	rel, err := getRelease(ctx, db, "crucible", "machine-default", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if !rel.Public {
		t.Error("Public = false, want true")
	}
}

func TestMakePublicNotFound(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if err := makePublic(ctx, db, "crucible", "machine-default", "9.9.9"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("makePublic() = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestDeleteRelease(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	insertTestRelease(t, ctx, db, "1.0.0", "/archives/a")

	if err := deleteRelease(ctx, db, "crucible", "machine-default", "1.0.0"); err != nil {
		t.Fatalf("deleteRelease() = %v, want nil", err)
	}
	if _, err := getRelease(ctx, db, "crucible", "machine-default", "1.0.0"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("getRelease() after removal = %v, want %v", err, sql.ErrNoRows)
	}
}

func TestListNamespacesAfter(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := insertNamespace(ctx, db, "acme", registry.NamespaceInfo{}); err != nil {
		t.Fatal(err)
	}

	all, err := listNamespaces(ctx, db, "", 10)
	if err != nil {
		t.Fatalf("listNamespaces() = %v, want nil", err)
	}
	if len(all) != 2 || all[0].Name != "acme" || all[1].Name != "crucible" {
		t.Errorf("listNamespaces() = %+v, want acme and crucible", all)
	}
	rest, err := listNamespaces(ctx, db, "acme", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 1 || rest[0].Name != "crucible" {
		t.Errorf("listNamespaces(after acme) = %+v, want crucible", rest)
	}
}

func TestListResourcesLimit(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	if _, err := insertResource(ctx, db, "crucible", "alpha", registry.ResourceInfo{Type: "service"}); err != nil {
		t.Fatal(err)
	}

	got, err := listResources(ctx, db, "crucible", "", 1)
	if err != nil {
		t.Fatalf("listResources() = %v, want nil", err)
	}
	if len(got) != 1 || got[0].Name != "alpha" {
		t.Errorf("listResources() = %+v, want alpha", got)
	}
}

func TestListReleases(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	insertTestRelease(t, ctx, db, "1.0.0", "/archives/a")

	got, err := listReleases(ctx, db, "crucible", "machine-default", releaseKey{}, 10)
	if err != nil {
		t.Fatalf("listReleases() = %v, want nil", err)
	}
	if len(got) != 1 || got[0].Version != "1.0.0" || got[0].Namespace != "crucible" || got[0].Resource != "machine-default" {
		t.Errorf("listReleases() = %+v, want release 1.0.0", got)
	}
}

func TestListPublicVersions(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	insertTestRelease(t, ctx, db, "1.0.0", "/archives/a")
	insertTestRelease(t, ctx, db, "2.0.0", "/archives/b")
	if err := makePublic(ctx, db, "crucible", "machine-default", "1.0.0"); err != nil {
		t.Fatal(err)
	}

	got, err := listPublicVersions(ctx, db, "crucible", "machine-default")
	if err != nil {
		t.Fatalf("listPublicVersions() = %v, want nil", err)
	}
	if len(got) != 1 || got[0] != "1.0.0" {
		t.Errorf("listPublicVersions() = %v, want [1.0.0]", got)
	}
}

func TestListArchivePaths(t *testing.T) {
	_, db, ctx := newStoreForTest(t)
	insertTestRelease(t, ctx, db, "1.0.0", "/archives/a")
	insertTestRelease(t, ctx, db, "2.0.0", "/archives/b")

	got, err := listArchivePaths(ctx, db)
	if err != nil {
		t.Fatalf("listArchivePaths() = %v, want nil", err)
	}
	if _, ok := got["/archives/a"]; !ok || len(got) != 2 {
		t.Errorf("listArchivePaths() = %v, want /archives/a and /archives/b", got)
	}
}
