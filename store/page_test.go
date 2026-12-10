package store

import (
	"encoding/base64"
	"testing"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
)

func TestPageLimit_Zero(t *testing.T) {
	if got := pageLimit(registry.Page{}); got != registry.DefaultPageLimit {
		t.Errorf("pageLimit() = %d, want %d", got, registry.DefaultPageLimit)
	}
}

func TestPageLimit_Set(t *testing.T) {
	if got := pageLimit(registry.Page{Limit: 7}); got != 7 {
		t.Errorf("pageLimit() = %d, want 7", got)
	}
}

func TestCheckPage_Invalid(t *testing.T) {
	assertCode(t, checkPage(registry.Page{Limit: -1}), registry.ErrorCodeBadRequest)
}

func TestNameCursor_RoundTrip(t *testing.T) {
	name, err := decodeNameCursor(encodeNameCursor("acme"), reference.ValidateNamespace)
	if err != nil {
		t.Fatal(err)
	}
	if name != "acme" {
		t.Errorf("name = %q, want %q", name, "acme")
	}
}

func TestDecodeNameCursor_Empty(t *testing.T) {
	name, err := decodeNameCursor("", reference.ValidateNamespace)
	if err != nil {
		t.Fatal(err)
	}
	if name != "" {
		t.Errorf("name = %q, want empty", name)
	}
}

func TestDecodeNameCursor_NotBase64(t *testing.T) {
	_, err := decodeNameCursor("not a cursor", reference.ValidateNamespace)
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestDecodeNameCursor_InvalidName(t *testing.T) {
	_, err := decodeNameCursor(encodeNameCursor("Not Valid"), reference.ValidateNamespace)
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestReleaseCursor_RoundTrip(t *testing.T) {
	key, err := decodeReleaseCursor(encodeReleaseCursor(registry.Release{
		Version:   "1.2.3",
		CreatedAt: 42,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if key != (releaseKey{
		CreatedAt: 42,
		Version:   "1.2.3",
	}) {
		t.Errorf("key = %+v, want {42 1.2.3}", key)
	}
}

func TestDecodeReleaseCursor_Empty(t *testing.T) {
	key, err := decodeReleaseCursor("")
	if err != nil {
		t.Fatal(err)
	}
	if key != (releaseKey{}) {
		t.Errorf("key = %+v, want zero", key)
	}
}

func TestDecodeReleaseCursor_NotBase64(t *testing.T) {
	_, err := decodeReleaseCursor("not a cursor")
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestDecodeReleaseCursor_NotJSON(t *testing.T) {
	_, err := decodeReleaseCursor(base64.RawURLEncoding.EncodeToString([]byte("acme")))
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestDecodeReleaseCursor_NoCreationTime(t *testing.T) {
	_, err := decodeReleaseCursor(encodeReleaseCursor(registry.Release{Version: "1.2.3"}))
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestDecodeReleaseCursor_InvalidVersion(t *testing.T) {
	_, err := decodeReleaseCursor(encodeReleaseCursor(registry.Release{
		Version:   "bad",
		CreatedAt: 42,
	}))
	assertCode(t, err, registry.ErrorCodeBadRequest)
}
