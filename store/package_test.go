package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/archive"
)

func encodePackage(t *testing.T, m *manifest.Manifest) []byte {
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

func buildPackage(t *testing.T, name string, typ manifest.ResourceType, version string) []byte {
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
	return encodePackage(t, &manifest.Manifest{
		Resource: manifest.Resource{
			Type:    typ,
			Name:    name,
			Version: version,
		},
		Config: config,
	})
}

func TestCheckPackage(t *testing.T) {
	pkg := buildPackage(t, "crucible/machine-default", manifest.TypeMachine, "1.2.3")

	if err := checkPackage(bytes.NewReader(pkg), "crucible", "machine-default", "machine", "1.2.3"); err != nil {
		t.Errorf("checkPackage() = %v, want nil", err)
	}
}

func TestCheckPackageCanonicalVersion(t *testing.T) {
	pkg := buildPackage(t, "crucible/machine-default", manifest.TypeMachine, "v1.2.3+build.7")

	if err := checkPackage(bytes.NewReader(pkg), "crucible", "machine-default", "machine", "1.2.3"); err != nil {
		t.Errorf("checkPackage() = %v, want nil", err)
	}
}

func TestCheckPackageNotArchive(t *testing.T) {
	err := checkPackage(strings.NewReader("not an archive"), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckPackageNoManifest(t *testing.T) {
	pkg := archiveFile(t, "other.yaml", []byte("version: 0"))

	err := checkPackage(bytes.NewReader(pkg), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckPackageManifestTooLarge(t *testing.T) {
	pkg := archiveFile(t, manifest.ManifestFile, bytes.Repeat([]byte("#"), maxManifestSize+1))

	err := checkPackage(bytes.NewReader(pkg), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckPackageManifestNotValid(t *testing.T) {
	pkg := archiveFile(t, manifest.ManifestFile, []byte("version: 0\nresource:\n  type: machine\n"))

	err := checkPackage(bytes.NewReader(pkg), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckPackageOtherName(t *testing.T) {
	pkg := buildPackage(t, "crucible/other", manifest.TypeMachine, "1.2.3")

	err := checkPackage(bytes.NewReader(pkg), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckPackageOtherType(t *testing.T) {
	pkg := buildPackage(t, "crucible/machine-default", manifest.TypeInterface, "1.2.3")

	err := checkPackage(bytes.NewReader(pkg), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckPackageOtherVersion(t *testing.T) {
	pkg := buildPackage(t, "crucible/machine-default", manifest.TypeMachine, "1.2.4")

	err := checkPackage(bytes.NewReader(pkg), "crucible", "machine-default", "machine", "1.2.3")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckPackageBlueprint(t *testing.T) {
	pkg := encodePackage(t, &manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeBlueprint,
			Name:    "acme/shop",
			Version: "1.0.0",
		},
		Config: &manifest.Blueprint{
			Services: []manifest.Ref{
				{ID: "api", Ref: "acme/api 1.0.0"},
			},
		},
	})

	if err := checkPackage(bytes.NewReader(pkg), "acme", "shop", "blueprint", "1.0.0"); err != nil {
		t.Errorf("checkPackage() = %v, want nil", err)
	}
}

func TestCheckPackageBlueprintLocalFile(t *testing.T) {
	pkg := encodePackage(t, &manifest.Manifest{
		Resource: manifest.Resource{
			Type:    manifest.TypeBlueprint,
			Name:    "acme/shop",
			Version: "1.0.0",
		},
		Config: &manifest.Blueprint{
			Services: []manifest.Ref{
				{ID: "web", Ref: "file:dist/web.tar.zst"},
			},
		},
	})

	err := checkPackage(bytes.NewReader(pkg), "acme", "shop", "blueprint", "1.0.0")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}
