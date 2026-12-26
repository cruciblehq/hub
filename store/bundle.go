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

// Most bytes a bundle's manifest may have.
const maxManifestSize = 1 << 20

// Message of a refusal of a bundle whose manifest is not valid, with %s for
// the reason the manifest is not valid.
const errMsgBundleManifestInvalid = "the bundle manifest is not valid because %s"

// Checks that a bundle holds the release it is uploaded as.
//
// r reads the bundle, a Zstandard tar with the manifest at its root. The
// manifest must be valid, name the resource namespace/resource, have the
// resource type typ, and have a version whose canonical form is version. A
// blueprint must also be portable. Fails with [registry.ErrorCodeBadRequest]
// otherwise.
func checkBundle(r io.Reader, namespace, resource, typ, version string) error {
	m, err := readBundleManifest(r)
	if err != nil {
		return err
	}
	if expected := fmt.Sprintf("%s/%s", namespace, resource); m.Resource.Name != expected {
		return badBundle("bundle names resource %q where %q is expected", m.Resource.Name, expected)
	}
	if string(m.Resource.Type) != typ {
		return badBundle("bundle has resource type %q where %q is expected", m.Resource.Type, typ)
	}
	v, err := reference.ParseVersion(m.Resource.Version)
	if err != nil {
		return badBundle(errMsgBundleManifestInvalid, crex.Reason(err))
	}
	if v.String() != version {
		return badBundle("bundle has version %q where %q is expected", m.Resource.Version, version)
	}

	if bp, ok := m.Config.(*manifest.Blueprint); ok {
		if err := bp.ValidatePortable(); err != nil {
			return badBundle("the bundle blueprint cannot be used on other machines because %s", crex.Reason(err))
		}
	}
	return nil
}

// Reads the manifest at the root of the bundle r reads, a Zstandard tar, and
// checks that it is valid. Fails with [registry.ErrorCodeBadRequest] otherwise.
func readBundleManifest(r io.Reader) (*manifest.Manifest, error) {
	data, err := archive.ReadFile(r, archive.Zstd, manifest.ManifestFile, maxManifestSize)
	switch {
	case errors.Is(err, archive.ErrFileNotFound):
		return nil, badBundle("bundle has no manifest %q at its root", manifest.ManifestFile)
	case errors.Is(err, archive.ErrFileTooLarge):
		return nil, badBundle("bundle manifest %q is larger than %d bytes", manifest.ManifestFile, maxManifestSize)
	case err != nil:
		return nil, badBundle("bundle is not a tar archive compressed with Zstandard")
	}
	m, err := manifest.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, badBundle(errMsgBundleManifestInvalid, crex.Reason(err))
	}
	if err := m.Validate(); err != nil {
		return nil, badBundle(errMsgBundleManifestInvalid, crex.Reason(err))
	}
	return m, nil
}

// Returns a bad request error with the message format fills with args.
func badBundle(format string, args ...any) *registry.Error {
	return &registry.Error{
		Code:    registry.ErrorCodeBadRequest,
		Message: fmt.Sprintf(format, args...),
	}
}
