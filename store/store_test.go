package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
)

func assertCode(t *testing.T, err error, want registry.ErrorCode) {
	t.Helper()
	var regErr *registry.Error
	if !errors.As(err, &regErr) || regErr.Code != want {
		t.Fatalf("error = %v, want code %s", err, want)
	}
}

func machineBundle(t *testing.T, version string) *bytes.Reader {
	t.Helper()
	return bytes.NewReader(buildBundle(t, "crucible/machine-default", manifest.TypeMachine, version))
}

func otherMachineBuild(t *testing.T, version string) *bytes.Reader {
	t.Helper()
	return bytes.NewReader(encodeBundle(t, &manifest.Manifest{
		Resource: manifest.Resource{
			Type:        manifest.TypeMachine,
			Name:        "crucible/machine-default",
			Description: "another build",
			Version:     version,
		},
		Config: &manifest.Machine{
			Agent: "4a57508c0e1f2d3b4a5c6d7e8f9a0b1c2d3e4f50",
		},
	}))
}

func archiveFiles(t *testing.T, s *SQLStore) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(s.archiveRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func pushRelease(t *testing.T, s *SQLStore, ctx context.Context, version string, public bool) {
	t.Helper()
	if _, err := s.CreateRelease(ctx, "crucible", "machine-default", version, registry.ReleaseInfo{}, machineBundle(t, version)); err != nil {
		t.Fatalf("create %s: %v", version, err)
	}
	if !public {
		return
	}
	if _, err := s.MakeReleasePublic(ctx, "crucible", "machine-default", version); err != nil {
		t.Fatalf("make %s public: %v", version, err)
	}
}

func TestMakeReleasePublic(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", true)

	rel, err := s.ReadRelease(ctx, "crucible", "machine-default", "0.2.0")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !rel.Public {
		t.Fatal("Public = false, want true")
	}
}

func TestMakeReleasePublicAlreadyPublic(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", true)

	_, err := s.MakeReleasePublic(ctx, "crucible", "machine-default", "0.2.0")
	assertCode(t, err, registry.ErrorCodeReleasePublic)
}

func TestMakeReleasePublicMissing(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.MakeReleasePublic(ctx, "crucible", "machine-default", "0.2.0")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestMakeReleasePublicPrerelease(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0-dev.1", false)

	_, err := s.MakeReleasePublic(ctx, "crucible", "machine-default", "0.2.0-dev.1")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCreateReleaseRefusesAnotherBuild(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", false)

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.0", registry.ReleaseInfo{}, otherMachineBuild(t, "0.2.0"))
	assertCode(t, err, registry.ErrorCodeReleaseExists)
}

func TestCreateReleaseRefusesSameBuildAgain(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	uploaded := buildBundle(t, "crucible/machine-default", manifest.TypeMachine, "0.2.0")
	if _, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.0", registry.ReleaseInfo{}, bytes.NewReader(uploaded)); err != nil {
		t.Fatalf("create: %v", err)
	}

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.0", registry.ReleaseInfo{}, bytes.NewReader(uploaded))
	assertCode(t, err, registry.ErrorCodeReleaseExists)
}

func TestCreateReleaseRefusesPublicRelease(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", true)

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.0", registry.ReleaseInfo{}, otherMachineBuild(t, "0.2.0"))
	assertCode(t, err, registry.ErrorCodeReleaseExists)
}

func TestCreateReleaseCanonicalVersion(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	rel, err := s.CreateRelease(ctx, "crucible", "machine-default", "v1.2.3+a", registry.ReleaseInfo{}, machineBundle(t, "1.2.3"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if rel.Version != "1.2.3" {
		t.Errorf("Version = %q, want %q", rel.Version, "1.2.3")
	}

	read, err := s.ReadRelease(ctx, "crucible", "machine-default", "1.2.3")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if read.Version != "1.2.3" {
		t.Errorf("Version = %q, want %q", read.Version, "1.2.3")
	}
}

func TestCreateReleaseBuildMetadataIsSameVersion(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "1.2.3", false)

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "1.2.3+b", registry.ReleaseInfo{}, otherMachineBuild(t, "1.2.3"))
	assertCode(t, err, registry.ErrorCodeReleaseExists)
}

func TestCreateReleaseInvalidVersion(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "not a version", registry.ReleaseInfo{}, machineBundle(t, "1.2.3"))
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCreateReleaseBadBundleRecordsNothing(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	uploaded := buildBundle(t, "crucible/other", manifest.TypeMachine, "1.2.3")

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "1.2.3", registry.ReleaseInfo{}, bytes.NewReader(uploaded))
	assertCode(t, err, registry.ErrorCodeBadRequest)

	_, err = s.ReadRelease(ctx, "crucible", "machine-default", "1.2.3")
	assertCode(t, err, registry.ErrorCodeNotFound)
	if files := archiveFiles(t, s); len(files) != 0 {
		t.Errorf("archive files = %v, want none", files)
	}
}

func TestCreateReleaseBundleOfOtherVersion(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "1.2.3", registry.ReleaseInfo{}, machineBundle(t, "1.2.4"))
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCreateReleaseCreatesPrivateRelease(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	uploaded := buildBundle(t, "crucible/machine-default", manifest.TypeMachine, "0.2.0")

	rel, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.0", registry.ReleaseInfo{}, bytes.NewReader(uploaded))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if rel.Public {
		t.Error("Public = true, want false")
	}
	if rel.Size != int64(len(uploaded)) {
		t.Errorf("Size = %d, want %d", rel.Size, len(uploaded))
	}
	if err := rel.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestCreateReleaseMissingResource(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.CreateRelease(ctx, "crucible", "missing", "0.2.0", registry.ReleaseInfo{}, bytes.NewReader(buildBundle(t, "crucible/missing", manifest.TypeMachine, "0.2.0")))
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestCreateReleaseFailedReadRecordsNothing(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	broken := io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(errors.New("connection lost")))

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.0", registry.ReleaseInfo{}, broken)
	if !errors.Is(err, ErrReceiveArchive) {
		t.Fatalf("CreateRelease() = %v, want %v", err, ErrReceiveArchive)
	}

	_, err = s.ReadRelease(ctx, "crucible", "machine-default", "0.2.0")
	assertCode(t, err, registry.ErrorCodeNotFound)

	if files := archiveFiles(t, s); len(files) != 0 {
		t.Errorf("archive files = %v, want none", files)
	}
}

func TestCreateReleaseBelowPublicOnSameLine(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.3", true)

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.1", registry.ReleaseInfo{}, machineBundle(t, "0.2.1"))
	assertCode(t, err, registry.ErrorCodeReleaseSuperseded)
}

func TestCreateReleasePrereleaseBelowPublic(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", true)

	_, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.0-dev.1", registry.ReleaseInfo{}, machineBundle(t, "0.2.0-dev.1"))
	assertCode(t, err, registry.ErrorCodeReleaseSuperseded)
}

func TestCreateReleaseOnOlderLine(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "1.0.0", true)

	if _, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.9.4", registry.ReleaseInfo{}, machineBundle(t, "0.9.4")); err != nil {
		t.Fatalf("create 0.9.4: %v", err)
	}
}

func TestCreateReleaseBelowPrivateRelease(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.3", false)

	if _, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.1", registry.ReleaseInfo{}, machineBundle(t, "0.2.1")); err != nil {
		t.Fatalf("create 0.2.1: %v", err)
	}
}

func TestMakeReleasePublicBelowPublicOnSameLine(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.1", false)
	pushRelease(t, s, ctx, "0.2.3", true)

	_, err := s.MakeReleasePublic(ctx, "crucible", "machine-default", "0.2.1")
	assertCode(t, err, registry.ErrorCodeReleaseSuperseded)
}

func TestRemoveReleasePublicIsRefused(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", true)

	err := s.RemoveRelease(ctx, "crucible", "machine-default", "0.2.0")
	assertCode(t, err, registry.ErrorCodeReleasePublic)
}

func TestRemoveReleasePrivate(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", false)

	if err := s.RemoveRelease(ctx, "crucible", "machine-default", "0.2.0"); err != nil {
		t.Fatalf("remove: %v", err)
	}
}

func TestRemoveReleaseCanonicalVersion(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", false)

	if err := s.RemoveRelease(ctx, "crucible", "machine-default", "v0.2.0+a"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	_, err := s.ReadRelease(ctx, "crucible", "machine-default", "0.2.0")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveReleaseVersionCanBeReused(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", false)
	if err := s.RemoveRelease(ctx, "crucible", "machine-default", "0.2.0"); err != nil {
		t.Fatalf("remove: %v", err)
	}

	if _, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.0", registry.ReleaseInfo{}, otherMachineBuild(t, "0.2.0")); err != nil {
		t.Fatalf("create again: %v", err)
	}
}

func TestMakeReleasePublicCanonicalVersion(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", false)

	rel, err := s.MakeReleasePublic(ctx, "crucible", "machine-default", "v0.2.0")
	if err != nil {
		t.Fatalf("make public: %v", err)
	}
	if !rel.Public {
		t.Error("Public = false, want true")
	}
	if rel.Version != "0.2.0" {
		t.Errorf("Version = %q, want %q", rel.Version, "0.2.0")
	}
}

func TestRemoveReleaseMissing(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	err := s.RemoveRelease(ctx, "crucible", "machine-default", "0.2.0")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveReleaseMissingResource(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	err := s.RemoveRelease(ctx, "crucible", "missing", "0.2.0")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestDownloadArchive(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	uploaded := buildBundle(t, "crucible/machine-default", manifest.TypeMachine, "0.2.0")
	if _, err := s.CreateRelease(ctx, "crucible", "machine-default", "0.2.0", registry.ReleaseInfo{}, bytes.NewReader(uploaded)); err != nil {
		t.Fatalf("create: %v", err)
	}

	r, err := s.DownloadArchive(ctx, "crucible", "machine-default", "v0.2.0")
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(data, uploaded) {
		t.Errorf("archive has %d bytes, want the %d bytes uploaded", len(data), len(uploaded))
	}
}

func TestDownloadArchiveMissing(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.DownloadArchive(ctx, "crucible", "machine-default", "0.2.0")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func latestVersion(t *testing.T, s *SQLStore, ctx context.Context) *string {
	t.Helper()
	res, err := s.ReadResource(ctx, "crucible", "machine-default")
	if err != nil {
		t.Fatalf("read resource: %v", err)
	}
	return res.LatestVersion
}

func TestLatestVersionNoPublicRelease(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", false)

	if got := latestVersion(t, s, ctx); got != nil {
		t.Errorf("LatestVersion = %q, want nil", *got)
	}
}

func TestLatestVersionUsesSemanticOrder(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.10.0", true)
	pushRelease(t, s, ctx, "0.9.0", true)

	got := latestVersion(t, s, ctx)
	if got == nil {
		t.Fatalf("LatestVersion = nil, want %q", "0.10.0")
	}
	if *got != "0.10.0" {
		t.Errorf("LatestVersion = %q, want %q", *got, "0.10.0")
	}
}

func TestLatestVersionIgnoresPrivateReleases(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", true)
	pushRelease(t, s, ctx, "0.3.0", false)

	got := latestVersion(t, s, ctx)
	if got == nil {
		t.Fatalf("LatestVersion = nil, want %q", "0.2.0")
	}
	if *got != "0.2.0" {
		t.Errorf("LatestVersion = %q, want %q", *got, "0.2.0")
	}
}

func TestListResourcesMissingNamespace(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.ListResources(ctx, "missing", registry.Page{})
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestListReleasesMissingResource(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.ListReleases(ctx, "crucible", "missing", registry.Page{})
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestListReleasesMissingNamespace(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.ListReleases(ctx, "missing", "machine-default", registry.Page{})
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestListReleasesEmpty(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	list, err := s.ListReleases(ctx, "crucible", "machine-default", registry.Page{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list.Releases) != 0 {
		t.Errorf("len(Releases) = %d, want 0", len(list.Releases))
	}
	if list.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", list.NextCursor)
	}
}

func createNamespaces(t *testing.T, s *SQLStore, ctx context.Context, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := s.CreateNamespace(ctx, name, registry.NamespaceInfo{}); err != nil {
			t.Fatalf("create namespace %s: %v", name, err)
		}
	}
}

func namespaceNames(list *registry.NamespaceList) string {
	names := make([]string, len(list.Namespaces))
	for i, ns := range list.Namespaces {
		names[i] = ns.Name
	}
	return strings.Join(names, ",")
}

func TestListNamespacesFirstPage(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	createNamespaces(t, s, ctx, "beta", "acme")

	list, err := s.ListNamespaces(ctx, registry.Page{Limit: 2})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := namespaceNames(list); got != "acme,beta" {
		t.Errorf("namespaces = %q, want %q", got, "acme,beta")
	}
	if list.NextCursor == "" {
		t.Error("NextCursor = empty, want a cursor")
	}
}

func TestListNamespacesNextPage(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	createNamespaces(t, s, ctx, "beta", "acme")

	first, err := s.ListNamespaces(ctx, registry.Page{Limit: 2})
	if err != nil {
		t.Fatalf("list first: %v", err)
	}
	last, err := s.ListNamespaces(ctx, registry.Page{
		Cursor: first.NextCursor,
		Limit:  2,
	})
	if err != nil {
		t.Fatalf("list next: %v", err)
	}
	if got := namespaceNames(last); got != "crucible" {
		t.Errorf("namespaces = %q, want %q", got, "crucible")
	}
	if last.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", last.NextCursor)
	}
}

func TestListNamespacesExactlyFullPageIsLast(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	createNamespaces(t, s, ctx, "acme")

	list, err := s.ListNamespaces(ctx, registry.Page{Limit: 2})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list.Namespaces) != 2 {
		t.Errorf("len(Namespaces) = %d, want 2", len(list.Namespaces))
	}
	if list.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", list.NextCursor)
	}
}

func TestListNamespacesDefaultLimit(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	for i := range registry.DefaultPageLimit {
		createNamespaces(t, s, ctx, fmt.Sprintf("ns-%03d", i))
	}

	list, err := s.ListNamespaces(ctx, registry.Page{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list.Namespaces) != registry.DefaultPageLimit {
		t.Errorf("len(Namespaces) = %d, want %d", len(list.Namespaces), registry.DefaultPageLimit)
	}
	// With crucible, there is one namespace more than the default limit.
	if list.NextCursor == "" {
		t.Error("NextCursor = empty, want a cursor")
	}
}

func TestListNamespacesResourceCount(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	list, err := s.ListNamespaces(ctx, registry.Page{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list.Namespaces) != 1 {
		t.Fatalf("len(Namespaces) = %d, want 1", len(list.Namespaces))
	}
	if list.Namespaces[0].ResourceCount != 1 {
		t.Errorf("ResourceCount = %d, want 1", list.Namespaces[0].ResourceCount)
	}
}

func TestListNamespacesInvalidLimit(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.ListNamespaces(ctx, registry.Page{Limit: registry.MaxPageLimit + 1})
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestListNamespacesMalformedCursor(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.ListNamespaces(ctx, registry.Page{Cursor: "not a cursor"})
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestListResourcesPages(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	if _, err := s.CreateResource(ctx, "crucible", "runtime", registry.ResourceInfo{Type: "runtime"}); err != nil {
		t.Fatalf("create resource: %v", err)
	}

	first, err := s.ListResources(ctx, "crucible", registry.Page{Limit: 1})
	if err != nil {
		t.Fatalf("list first: %v", err)
	}
	if len(first.Resources) != 1 || first.Resources[0].Name != "machine-default" {
		t.Fatalf("first page = %+v, want machine-default only", first.Resources)
	}
	if first.NextCursor == "" {
		t.Fatal("NextCursor = empty, want a cursor")
	}

	last, err := s.ListResources(ctx, "crucible", registry.Page{
		Cursor: first.NextCursor,
		Limit:  1,
	})
	if err != nil {
		t.Fatalf("list next: %v", err)
	}
	if len(last.Resources) != 1 || last.Resources[0].Name != "runtime" {
		t.Fatalf("last page = %+v, want runtime only", last.Resources)
	}
	if last.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", last.NextCursor)
	}
}

func TestListResourcesReleaseCount(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.1.0", false)
	pushRelease(t, s, ctx, "0.2.0", true)

	list, err := s.ListResources(ctx, "crucible", registry.Page{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list.Resources) != 1 {
		t.Fatalf("len(Resources) = %d, want 1", len(list.Resources))
	}
	res := list.Resources[0]
	if res.Namespace != "crucible" {
		t.Errorf("Namespace = %q, want %q", res.Namespace, "crucible")
	}
	if res.ReleaseCount != 2 {
		t.Errorf("ReleaseCount = %d, want 2", res.ReleaseCount)
	}
	if res.LatestVersion == nil || *res.LatestVersion != "0.2.0" {
		t.Errorf("LatestVersion = %v, want %q", res.LatestVersion, "0.2.0")
	}
}

func TestListResourcesInvalidLimit(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.ListResources(ctx, "crucible", registry.Page{Limit: -1})
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestListResourcesMalformedCursor(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.ListResources(ctx, "crucible", registry.Page{Cursor: "not a cursor"})
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestListReleasesPages(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.1.0", false)
	pushRelease(t, s, ctx, "0.2.0", false)
	pushRelease(t, s, ctx, "0.3.0", false)

	first, err := s.ListReleases(ctx, "crucible", "machine-default", registry.Page{Limit: 2})
	if err != nil {
		t.Fatalf("list first: %v", err)
	}
	if len(first.Releases) != 2 || first.Releases[0].Version != "0.1.0" || first.Releases[1].Version != "0.2.0" {
		t.Fatalf("first page = %+v, want 0.1.0 and 0.2.0", first.Releases)
	}
	if first.NextCursor == "" {
		t.Fatal("NextCursor = empty, want a cursor")
	}

	last, err := s.ListReleases(ctx, "crucible", "machine-default", registry.Page{
		Cursor: first.NextCursor,
		Limit:  2,
	})
	if err != nil {
		t.Fatalf("list next: %v", err)
	}
	if len(last.Releases) != 1 || last.Releases[0].Version != "0.3.0" {
		t.Fatalf("last page = %+v, want 0.3.0 only", last.Releases)
	}
	if last.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", last.NextCursor)
	}
}

func TestListReleasesHaveArchiveDetails(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.1.0", false)

	list, err := s.ListReleases(ctx, "crucible", "machine-default", registry.Page{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list.Releases) != 1 {
		t.Fatalf("len(Releases) = %d, want 1", len(list.Releases))
	}
	if err := list.Releases[0].Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestListReleasesInvalidLimit(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.ListReleases(ctx, "crucible", "machine-default", registry.Page{Limit: -1})
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestListReleasesMalformedCursor(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.ListReleases(ctx, "crucible", "machine-default", registry.Page{Cursor: "not a cursor"})
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestReadNamespaceResourceCount(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	ns, err := s.ReadNamespace(ctx, "crucible")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if ns.ResourceCount != 1 {
		t.Errorf("ResourceCount = %d, want 1", ns.ResourceCount)
	}
}

func TestReadResourceReleaseCount(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.1.0", false)
	pushRelease(t, s, ctx, "0.2.0", false)

	res, err := s.ReadResource(ctx, "crucible", "machine-default")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if res.Namespace != "crucible" {
		t.Errorf("Namespace = %q, want %q", res.Namespace, "crucible")
	}
	if res.ReleaseCount != 2 {
		t.Errorf("ReleaseCount = %d, want 2", res.ReleaseCount)
	}
}

func TestRemoveResourceWithReleases(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	pushRelease(t, s, ctx, "0.2.0", false)

	err := s.RemoveResource(ctx, "crucible", "machine-default")
	assertCode(t, err, registry.ErrorCodeResourceNotEmpty)
}

func TestRemoveResourceEmpty(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	if err := s.RemoveResource(ctx, "crucible", "machine-default"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	_, err := s.ReadResource(ctx, "crucible", "machine-default")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveResourceMissing(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	err := s.RemoveResource(ctx, "crucible", "missing")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveResourceMissingNamespace(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	err := s.RemoveResource(ctx, "missing", "machine-default")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestCreateNamespace(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	ns, err := s.CreateNamespace(ctx, "acme", registry.NamespaceInfo{Description: "first"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if ns.Name != "acme" {
		t.Errorf("Name = %q, want %q", ns.Name, "acme")
	}
	if ns.Description != "first" {
		t.Errorf("Description = %q, want %q", ns.Description, "first")
	}
}

func TestCreateNamespaceExists(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.CreateNamespace(ctx, "crucible", registry.NamespaceInfo{})
	assertCode(t, err, registry.ErrorCodeNamespaceExists)
}

func TestCreateNamespaceInvalidName(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.CreateNamespace(ctx, "Not Valid", registry.NamespaceInfo{})
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCreateResource(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	res, err := s.CreateResource(ctx, "crucible", "runtime", registry.ResourceInfo{Type: "runtime"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if res.Name != "runtime" {
		t.Errorf("Name = %q, want %q", res.Name, "runtime")
	}
	if res.Type != "runtime" {
		t.Errorf("Type = %q, want %q", res.Type, "runtime")
	}
}

func TestCreateResourceExists(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.CreateResource(ctx, "crucible", "machine-default", registry.ResourceInfo{Type: "machine"})
	assertCode(t, err, registry.ErrorCodeResourceExists)
}

func TestCreateResourceMissingNamespace(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.CreateResource(ctx, "missing", "runtime", registry.ResourceInfo{Type: "runtime"})
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestCreateResourceInvalidName(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.CreateResource(ctx, "crucible", "Not Valid", registry.ResourceInfo{Type: "runtime"})
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestRemoveNamespaceWithResources(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	err := s.RemoveNamespace(ctx, "crucible")
	assertCode(t, err, registry.ErrorCodeNamespaceNotEmpty)
}

func TestRemoveNamespaceEmpty(t *testing.T) {
	s, _, ctx := newStoreForTest(t)
	if err := s.RemoveResource(ctx, "crucible", "machine-default"); err != nil {
		t.Fatalf("remove resource: %v", err)
	}

	if err := s.RemoveNamespace(ctx, "crucible"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	_, err := s.ReadNamespace(ctx, "crucible")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveNamespaceMissing(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	err := s.RemoveNamespace(ctx, "missing")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveNamespaceWithResourcesKeepsNamespace(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	err := s.RemoveNamespace(ctx, "crucible")
	assertCode(t, err, registry.ErrorCodeNamespaceNotEmpty)
	if _, err := s.ReadNamespace(ctx, "crucible"); err != nil {
		t.Errorf("ReadNamespace() = %v, want nil", err)
	}
}

func TestUpdateNamespace(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	ns, err := s.UpdateNamespace(ctx, "crucible", registry.NamespaceUpdate{Description: "new"})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if ns.Name != "crucible" {
		t.Errorf("Name = %q, want %q", ns.Name, "crucible")
	}
	if ns.Description != "new" {
		t.Errorf("Description = %q, want %q", ns.Description, "new")
	}
}

func TestUpdateNamespaceMissing(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.UpdateNamespace(ctx, "missing", registry.NamespaceUpdate{Description: "new"})
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestUpdateResourceKeepsType(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	res, err := s.UpdateResource(ctx, "crucible", "machine-default", registry.ResourceUpdate{Description: "new"})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if res.Type != "machine" {
		t.Errorf("Type = %q, want %q", res.Type, "machine")
	}
	if res.Description != "new" {
		t.Errorf("Description = %q, want %q", res.Description, "new")
	}
}

func TestUpdateResourceMissing(t *testing.T) {
	s, _, ctx := newStoreForTest(t)

	_, err := s.UpdateResource(ctx, "crucible", "missing", registry.ResourceUpdate{Description: "new"})
	assertCode(t, err, registry.ErrorCodeNotFound)
}
