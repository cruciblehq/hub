package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/registry"
)

func encodeBundle(t *testing.T, m *manifest.Manifest) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := manifest.Encode(&data, m); err != nil {
		t.Fatalf("encode manifest: %v", err)
	}
	return archiveFile(t, manifest.ManifestFile, data.Bytes())
}

func archiveFile(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := archive.Write(&buf, dir, "", archive.Zstd); err != nil {
		t.Fatalf("write archive: %v", err)
	}
	return buf.Bytes()
}

func buildBundle(t *testing.T, name string, typ manifest.ResourceType, version string) []byte {
	t.Helper()
	var config any
	switch typ {
	case manifest.TypeMachine:
		config = &manifest.Machine{Agent: "4a57508c0e1f2d3b4a5c6d7e8f9a0b1c2d3e4f50"}
	case manifest.TypeInterface:
		config = &manifest.Interface{}
	case manifest.TypeBlueprint:
		config = &manifest.Blueprint{}
	default:
		t.Fatalf("no test config for resource type %q", typ)
	}
	return encodeBundle(t, &manifest.Manifest{
		Resource: manifest.Resource{
			Type:    typ,
			Name:    name,
			Version: version,
		},
		Config: config,
	})
}

func TestCheckBundle(t *testing.T) {
	data := buildBundle(t, "crucible/machine-default", manifest.TypeMachine, "1.2.3")

	if err := checkBundle(bytes.NewReader(data), "crucible", "machine-default", "machine", "1.2.3"); err != nil {
		t.Errorf("checkBundle() = %v, want nil", err)
	}
}

func TestCheckBundleCanonicalVersion(t *testing.T) {
	data := buildBundle(t, "crucible/machine-default", manifest.TypeMachine, "v1.2.3+build.7")

	if err := checkBundle(bytes.NewReader(data), "crucible", "machine-default", "machine", "1.2.3"); err != nil {
		t.Errorf("checkBundle() = %v, want nil", err)
	}
}

func TestCheckBundleNotArchive(t *testing.T) {
	err := checkBundle(strings.NewReader("not an archive"), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckBundleNoManifest(t *testing.T) {
	data := archiveFile(t, "other.yaml", []byte("version: 0"))

	err := checkBundle(bytes.NewReader(data), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckBundleManifestTooLarge(t *testing.T) {
	data := archiveFile(t, manifest.ManifestFile, bytes.Repeat([]byte("#"), maxManifestSize+1))

	err := checkBundle(bytes.NewReader(data), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckBundleManifestNotValid(t *testing.T) {
	data := archiveFile(t, manifest.ManifestFile, []byte("version: 0\nresource:\n  type: machine\n"))

	err := checkBundle(bytes.NewReader(data), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckBundleOtherName(t *testing.T) {
	data := buildBundle(t, "crucible/other", manifest.TypeMachine, "1.2.3")

	err := checkBundle(bytes.NewReader(data), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckBundleOtherType(t *testing.T) {
	data := buildBundle(t, "crucible/machine-default", manifest.TypeInterface, "1.2.3")

	err := checkBundle(bytes.NewReader(data), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckBundleOtherVersion(t *testing.T) {
	data := buildBundle(t, "crucible/machine-default", manifest.TypeMachine, "1.2.4")

	err := checkBundle(bytes.NewReader(data), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckBundleBlueprint(t *testing.T) {
	data := encodeBundle(t, &manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeBlueprint,
			Name:    "acme/shop",
			Version: "1.0.0",
		},
		Config: &manifest.Blueprint{
			Services: []manifest.ServiceRef{
				{Ref: manifest.Ref{ID: "api", Ref: "acme/api 1.0.0"}},
			},
		},
	})

	if err := checkBundle(bytes.NewReader(data), "acme", "shop", "blueprint", "1.0.0"); err != nil {
		t.Errorf("checkBundle() = %v, want nil", err)
	}
}

func TestCheckBundleBlueprintLocalFile(t *testing.T) {
	data := encodeBundle(t, &manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeBlueprint,
			Name:    "acme/shop",
			Version: "1.0.0",
		},
		Config: &manifest.Blueprint{
			Services: []manifest.ServiceRef{
				{Ref: manifest.Ref{ID: "web", Ref: "file:dist/web.tar.zst"}},
			},
		},
	})

	err := checkBundle(bytes.NewReader(data), "acme", "shop", "blueprint", "1.0.0")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}
