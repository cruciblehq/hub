package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/xhttp"
)

func buildBundle(t *testing.T, version string) []byte {
	t.Helper()
	var data bytes.Buffer
	err := manifest.Encode(&data, &manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeMachine,
			Name:    "crucible/machine-default",
			Version: version,
		},
		Config: &manifest.Machine{
			Agent: "4a57508c0e1f2d3b4a5c6d7e8f9a0b1c2d3e4f50",
		},
	})
	if err != nil {
		t.Fatalf("encode manifest: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, manifest.ManifestFile), data.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := archive.Write(&out, dir, "", archive.Zstd); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	return out.Bytes()
}

func newResourceServer(t *testing.T, maxArchiveSize int64) (*httptest.Server, *registry.Client) {
	t.Helper()
	srv, client := newTestServer(t, newTestStore(t), nil, maxArchiveSize)
	ctx := context.Background()
	if _, err := client.CreateNamespace(ctx, "crucible", registry.NamespaceInfo{}); err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	if _, err := client.CreateResource(ctx, "crucible", "machine-default", registry.ResourceInfo{Type: "machine"}); err != nil {
		t.Fatalf("create resource: %v", err)
	}
	return srv, client
}

func createRelease(t *testing.T, client *registry.Client, version string) *registry.Release {
	t.Helper()
	rel, err := client.CreateRelease(context.Background(), "crucible", "machine-default", version, registry.ReleaseInfo{}, bytes.NewReader(buildBundle(t, version)))
	if err != nil {
		t.Fatalf("create release %s: %v", version, err)
	}
	return rel
}

func putRelease(t *testing.T, srv *httptest.Server, version string, data []byte) *http.Response {
	t.Helper()
	var body bytes.Buffer
	mw := xhttp.NewMultipartWriter(&body, registry.MediaTypeReleaseInfo, registry.BodyFormat)
	if err := mw.Write(registry.ReleaseInfo{}, registry.MediaTypeArchive, bytes.NewReader(data)); err != nil {
		t.Fatalf("write multipart body: %v", err)
	}
	url := fmt.Sprintf("%s%s", srv.URL, registry.ReleasePath("crucible", "machine-default", version))
	req, err := http.NewRequest(http.MethodPut, url, &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(xhttp.HeaderContentType, mw.ContentType())
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("put release: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestCreateRelease(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	uploaded := buildBundle(t, "1.0.0")

	rel, err := client.CreateRelease(context.Background(), "crucible", "machine-default", "1.0.0", registry.ReleaseInfo{}, bytes.NewReader(uploaded))
	if err != nil {
		t.Fatalf("CreateRelease() = %v", err)
	}
	if rel.Version != "1.0.0" {
		t.Errorf("Version = %q, want %q", rel.Version, "1.0.0")
	}
	if rel.Public {
		t.Error("Public = true, want false")
	}
	if rel.Size != int64(len(uploaded)) {
		t.Errorf("Size = %d, want %d", rel.Size, len(uploaded))
	}
}

func TestCreateRelease_CanonicalVersion(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	ctx := context.Background()

	rel, err := client.CreateRelease(ctx, "crucible", "machine-default", "v1.2.3+a", registry.ReleaseInfo{}, bytes.NewReader(buildBundle(t, "1.2.3")))
	if err != nil {
		t.Fatalf("CreateRelease() = %v", err)
	}
	if rel.Version != "1.2.3" {
		t.Errorf("Version = %q, want %q", rel.Version, "1.2.3")
	}

	read, err := client.ReadRelease(ctx, "crucible", "machine-default", "v1.2.3+a")
	if err != nil {
		t.Fatalf("ReadRelease() = %v", err)
	}
	if read.Version != "1.2.3" {
		t.Errorf("Version = %q, want %q", read.Version, "1.2.3")
	}
}

func TestCreateRelease_Exists(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	createRelease(t, client, "1.0.0")

	_, err := client.CreateRelease(context.Background(), "crucible", "machine-default", "1.0.0", registry.ReleaseInfo{}, bytes.NewReader(buildBundle(t, "1.0.0")))
	assertCode(t, err, registry.ErrorCodeReleaseExists)
}

func TestCreateRelease_BadBundle(t *testing.T) {
	srv, _ := newResourceServer(t, testMaxArchiveSize)

	resp := putRelease(t, srv, "1.0.0", []byte("not an archive"))

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
	if regErr := decodeError(t, resp); regErr.Code != registry.ErrorCodeBadRequest {
		t.Errorf("Code = %q, want %q", regErr.Code, registry.ErrorCodeBadRequest)
	}
}

func TestCreateRelease_BundleVersionMismatch(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)

	_, err := client.CreateRelease(context.Background(), "crucible", "machine-default", "1.0.0", registry.ReleaseInfo{}, bytes.NewReader(buildBundle(t, "2.0.0")))
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCreateRelease_BodyTooLarge(t *testing.T) {
	srv, _ := newResourceServer(t, 64)

	resp := putRelease(t, srv, "1.0.0", buildBundle(t, "1.0.0"))

	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusRequestEntityTooLarge)
	}
	regErr := decodeError(t, resp)
	if regErr.Code != registry.ErrorCodeArchiveTooLarge {
		t.Errorf("Code = %q, want %q", regErr.Code, registry.ErrorCodeArchiveTooLarge)
	}
	if !strings.Contains(regErr.Message, "64 bytes") {
		t.Errorf("Message = %q, want the limit of 64 bytes", regErr.Message)
	}
}

func TestCreateRelease_ArchivePartTooLarge(t *testing.T) {
	// The message part fits in the limit, so the store hits it while copying the archive.
	srv, _ := newResourceServer(t, 10_000)
	data := make([]byte, 20_000)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}

	resp := putRelease(t, srv, "1.0.0", data)

	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusRequestEntityTooLarge)
	}
	if regErr := decodeError(t, resp); regErr.Code != registry.ErrorCodeArchiveTooLarge {
		t.Errorf("Code = %q, want %q", regErr.Code, registry.ErrorCodeArchiveTooLarge)
	}
}

func TestReadRelease(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	created := createRelease(t, client, "1.0.0")

	rel, err := client.ReadRelease(context.Background(), "crucible", "machine-default", "1.0.0")
	if err != nil {
		t.Fatalf("ReadRelease() = %v", err)
	}
	if rel.Digest != created.Digest {
		t.Errorf("Digest = %q, want %q", rel.Digest, created.Digest)
	}
}

func TestReadRelease_NotFound(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)

	_, err := client.ReadRelease(context.Background(), "crucible", "machine-default", "1.0.0")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestListReleases(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	ctx := context.Background()
	createRelease(t, client, "0.1.0")
	createRelease(t, client, "0.2.0")
	createRelease(t, client, "0.3.0")

	first, err := client.ListReleases(ctx, "crucible", "machine-default", registry.Page{Limit: 2})
	if err != nil {
		t.Fatalf("ListReleases() = %v", err)
	}
	if len(first.Releases) != 2 {
		t.Fatalf("len(first.Releases) = %d, want 2", len(first.Releases))
	}
	if first.NextCursor == "" {
		t.Fatal("NextCursor = \"\", want a cursor")
	}

	second, err := client.ListReleases(ctx, "crucible", "machine-default", registry.Page{
		Cursor: first.NextCursor,
		Limit:  2,
	})
	if err != nil {
		t.Fatalf("ListReleases() = %v", err)
	}
	if len(second.Releases) != 1 {
		t.Fatalf("len(second.Releases) = %d, want 1", len(second.Releases))
	}
	if second.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", second.NextCursor)
	}
}

func TestListReleases_ResourceNotFound(t *testing.T) {
	client := newNamespaceClient(t)

	_, err := client.ListReleases(context.Background(), "crucible", "machine-default", registry.Page{})
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestMakeReleasePublic(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	createRelease(t, client, "1.0.0")

	rel, err := client.MakeReleasePublic(context.Background(), "crucible", "machine-default", "1.0.0")
	if err != nil {
		t.Fatalf("MakeReleasePublic() = %v", err)
	}
	if !rel.Public {
		t.Error("Public = false, want true")
	}
}

func TestMakeReleasePublic_AlreadyPublic(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	ctx := context.Background()
	createRelease(t, client, "1.0.0")
	if _, err := client.MakeReleasePublic(ctx, "crucible", "machine-default", "1.0.0"); err != nil {
		t.Fatal(err)
	}

	_, err := client.MakeReleasePublic(ctx, "crucible", "machine-default", "1.0.0")
	assertCode(t, err, registry.ErrorCodeReleasePublic)
}

func TestRemoveRelease(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	ctx := context.Background()
	createRelease(t, client, "1.0.0")

	if err := client.RemoveRelease(ctx, "crucible", "machine-default", "1.0.0"); err != nil {
		t.Fatalf("RemoveRelease() = %v", err)
	}
	_, err := client.ReadRelease(ctx, "crucible", "machine-default", "1.0.0")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveRelease_Public(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	ctx := context.Background()
	createRelease(t, client, "1.0.0")
	if _, err := client.MakeReleasePublic(ctx, "crucible", "machine-default", "1.0.0"); err != nil {
		t.Fatal(err)
	}

	err := client.RemoveRelease(ctx, "crucible", "machine-default", "1.0.0")
	assertCode(t, err, registry.ErrorCodeReleasePublic)
}

func TestExportRelease(t *testing.T) {
	srv, client := newResourceServer(t, testMaxArchiveSize)
	uploaded := buildBundle(t, "1.0.0")
	if _, err := client.CreateRelease(context.Background(), "crucible", "machine-default", "1.0.0", registry.ReleaseInfo{}, bytes.NewReader(uploaded)); err != nil {
		t.Fatal(err)
	}

	resp, err := srv.Client().Get(fmt.Sprintf("%s%s", srv.URL, registry.ReleaseArchivePath("crucible", "machine-default", "v1.0.0")))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(data, uploaded) {
		t.Errorf("body has %d bytes, want the %d bytes of the bundle", len(data), len(uploaded))
	}
	if got := resp.Header.Get(xhttp.HeaderContentLength); got != strconv.Itoa(len(uploaded)) {
		t.Errorf("Content-Length = %q, want %q", got, strconv.Itoa(len(uploaded)))
	}
	if got := resp.Header.Get(xhttp.HeaderContentType); got != registry.MediaTypeArchive.String() {
		t.Errorf("Content-Type = %q, want %q", got, registry.MediaTypeArchive.String())
	}
	_, params, err := mime.ParseMediaType(resp.Header.Get(xhttp.HeaderContentDisposition))
	if err != nil {
		t.Fatal(err)
	}
	if params["filename"] != "machine-default-1.0.0.tar.zst" {
		t.Errorf("filename = %q, want %q", params["filename"], "machine-default-1.0.0.tar.zst")
	}
}

func TestExportRelease_NotFound(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)

	_, err := client.ExportRelease(context.Background(), "crucible", "machine-default", "1.0.0")
	assertCode(t, err, registry.ErrorCodeNotFound)
}
