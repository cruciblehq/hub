package store

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/archive"
	"github.com/cruciblehq/utils-go/crex"
)

// Most bytes the manifest of a package may have.
const maxManifestSize = 1 << 20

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
		return badPackage(errMsgPackageName, m.Resource.Name, expected)
	}
	if string(m.Resource.Type) != typ {
		return badPackage(errMsgPackageType, m.Resource.Type, typ)
	}
	v, err := reference.ParseVersion(m.Resource.Version)
	if err != nil {
		return badPackage(errMsgPackageManifestInvalid, crex.Reason(err))
	}
	if v.String() != version {
		return badPackage(errMsgPackageVersion, m.Resource.Version, version)
	}

	if bp, ok := m.Config.(*manifest.Blueprint); ok {
		if err := bp.ValidatePortable(); err != nil {
			return badPackage(errMsgPackageNotPortable, crex.Reason(err))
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
		return nil, badPackage(errMsgPackageNoManifest, manifest.ManifestFile)
	case errors.Is(err, archive.ErrFileTooLarge):
		return nil, badPackage(errMsgPackageManifestTooLarge, manifest.ManifestFile, maxManifestSize)
	case err != nil:
		return nil, badPackage(errMsgPackageNotArchive)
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
