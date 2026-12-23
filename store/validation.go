package store

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

// Checks a body or page a store method takes.
//
// Fails with [registry.ErrorCodeBadRequest] when it is not valid.
func checkBody(body codec.Validatable) error {
	if err := body.Validate(); err != nil {
		return &registry.Error{
			Code:    registry.ErrorCodeBadRequest,
			Message: crex.Reason(err),
		}
	}
	return nil
}

// Checks the namespace name a store method takes.
//
// Fails with [registry.ErrorCodeBadRequest] when the name is not valid.
func checkNamespace(namespace string) error {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return &registry.Error{
			Code:    registry.ErrorCodeBadRequest,
			Message: crex.Reason(err),
		}
	}
	return nil
}

// Checks the namespace and resource names a store method takes.
//
// Fails with [registry.ErrorCodeBadRequest] when a name is not valid.
func checkResource(namespace, resource string) error {
	if err := checkNamespace(namespace); err != nil {
		return err
	}
	if err := reference.ValidateName(resource); err != nil {
		return &registry.Error{
			Code:    registry.ErrorCodeBadRequest,
			Message: crex.Reason(err),
		}
	}
	return nil
}

// Checks the namespace, resource, and version a store method takes.
//
// Returns version's canonical form, which is the release's key. Fails with
// [registry.ErrorCodeBadRequest] when a name or the version is not valid.
func checkRelease(namespace, resource, version string) (string, error) {
	if err := checkResource(namespace, resource); err != nil {
		return "", err
	}
	v, err := reference.ParseVersion(version)
	if err != nil {
		return "", &registry.Error{
			Code:    registry.ErrorCodeBadRequest,
			Message: crex.Reason(err),
		}
	}
	return v.String(), nil
}
