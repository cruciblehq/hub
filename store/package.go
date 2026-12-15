package store

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

// Most bytes the manifest of a package may have.
const maxManifestSize = 1 << 20

const errMsgPackageManifestInvalid = "the package manifest is not valid because %s"

// Checks that a package archive holds the release it is uploaded as.
//
// pkg is the archive, a Zstandard tar with the manifest at its root. The
// manifest must be valid, name the resource namespace/resource, have the
// resource type typ, and have a version whose canonical form is version. A
// blueprint must also be portable. Fails with [registry.ErrorCodeBadRequest]
// otherwise.
func checkPackage(pkg io.Reader, namespace, resource, typ, version string) error {
	m, err := readPackageManifest(pkg)
	if err != nil {
		return err
	}
	if expected := fmt.Sprintf("%s/%s", namespace, resource); m.Resource.Name != expected {
		return badPackage("package names resource %q where %q is expected", m.Resource.Name, expected)
	}
	if string(m.Resource.Type) != typ {
		return badPackage("package has resource type %q where %q is expected", m.Resource.Type, typ)
	}
	v, err := reference.ParseVersion(m.Resource.Version)
	if err != nil {
		return badPackage(errMsgPackageManifestInvalid, crex.Reason(err))
	}
	if v.String() != version {
		return badPackage("package has version %q where %q is expected", m.Resource.Version, version)
	}

	if bp, ok := m.Config.(*manifest.Blueprint); ok {
		if err := bp.ValidatePortable(); err != nil {
			return badPackage("the package blueprint cannot be used on other machines because %s", crex.Reason(err))
		}
	}
	return nil
}

// Reads the manifest at the root of pkg, a Zstandard tar, and checks that it
// is valid. Fails with [registry.ErrorCodeBadRequest] otherwise.
func readPackageManifest(pkg io.Reader) (*manifest.Manifest, error) {
	data, err := archive.ReadFile(pkg, archive.Zstd, manifest.ManifestFile, maxManifestSize)
	switch {
	case errors.Is(err, archive.ErrFileNotFound):
		return nil, badPackage("package has no manifest %q at its root", manifest.ManifestFile)
	case errors.Is(err, archive.ErrFileTooLarge):
		return nil, badPackage("package manifest %q is larger than %d bytes", manifest.ManifestFile, maxManifestSize)
	case err != nil:
		return nil, badPackage("package is not a tar archive compressed with Zstandard")
	}
	m, err := manifest.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, badPackage(errMsgPackageManifestInvalid, crex.Reason(err))
	}
	if err := m.Validate(); err != nil {
		return nil, badPackage(errMsgPackageManifestInvalid, crex.Reason(err))
	}
	return m, nil
}

// Returns a bad request error with the message format fills with args.
func badPackage(format string, args ...any) *registry.Error {
	return &registry.Error{
		Code:    registry.ErrorCodeBadRequest,
		Message: fmt.Sprintf(format, args...),
	}
}
