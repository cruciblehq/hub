package store

import (
	"encoding/base64"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
)

const errMsgInvalidCursor = "page cursor was not issued by this registry"

// Position of a release in the release list, which is ordered by creation
// time, then by version.
//
// The zero value comes before every release.
type releaseKey struct {
	CreatedAt int64  `codec:"created_at"` // When the release was created.
	Version   string `codec:"version"`    // Version of the release.
}

// Returns the most items in a page.
//
// A zero limit means [registry.DefaultPageLimit].
func pageLimit(page registry.Page) int {
	if page.Limit == 0 {
		return registry.DefaultPageLimit
	}
	return page.Limit
}

// Checks that a page is valid.
//
// Fails with [registry.ErrorCodeBadRequest] if it is not.
func checkPage(page registry.Page) error {
	if err := page.Validate(); err != nil {
		return &registry.Error{
			Code:    registry.ErrorCodeBadRequest,
			Message: crex.Reason(err),
		}
	}
	return nil
}

// Encodes the name of the last item in a page as the cursor of the next page.
//
// The cursor is the name in unpadded base64url.
func encodeNameCursor(name string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(name))
}

// Decodes a cursor made by [encodeNameCursor] into the name the page starts
// after.
//
// An empty cursor gives an empty name, which comes before every name. validate
// checks the decoded name. A cursor that does not decode to a valid name fails
// with [registry.ErrorCodeBadRequest].
func decodeNameCursor(cursor string, validate func(string) error) (string, error) {
	if cursor == "" {
		return "", nil
	}
	data, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return "", &registry.Error{
			Code:    registry.ErrorCodeBadRequest,
			Message: errMsgInvalidCursor,
		}
	}
	name := string(data)
	if err := validate(name); err != nil {
		return "", &registry.Error{
			Code:    registry.ErrorCodeBadRequest,
			Message: errMsgInvalidCursor,
		}
	}
	return name, nil
}

// Encodes the key of the last release in a page as the cursor of the next page.
//
// The cursor is the key as JSON in unpadded base64url.
func encodeReleaseCursor(rel registry.Release) string {
	// Encoding a struct of an integer and a string cannot fail.
	data, _ := codec.Encode(releaseKey{
		CreatedAt: rel.CreatedAt,
		Version:   rel.Version,
	}, codec.JSON)
	return base64.RawURLEncoding.EncodeToString(data)
}

// Decodes a cursor made by [encodeReleaseCursor] into the key the page starts
// after.
//
// An empty cursor gives the zero key, which comes before every release. A
// cursor that does not decode to a key with a positive creation time and a
// valid version fails with [registry.ErrorCodeBadRequest].
func decodeReleaseCursor(cursor string) (releaseKey, error) {
	if cursor == "" {
		return releaseKey{}, nil
	}
	invalid := &registry.Error{
		Code:    registry.ErrorCodeBadRequest,
		Message: errMsgInvalidCursor,
	}
	data, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return releaseKey{}, invalid
	}
	var key releaseKey
	if err := codec.Decode(data, &key, codec.JSON); err != nil {
		return releaseKey{}, invalid
	}
	if key.CreatedAt <= 0 {
		return releaseKey{}, invalid
	}
	if _, err := reference.ParseVersion(key.Version); err != nil {
		return releaseKey{}, invalid
	}
	return key, nil
}
