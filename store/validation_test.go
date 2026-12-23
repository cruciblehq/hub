package store

import (
	"testing"

	"github.com/cruciblehq/crux/registry"
)

func assertBadRequest(t *testing.T, err error) {
	t.Helper()
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestCheckBody(t *testing.T) {
	if err := checkBody(&registry.ResourceInfo{Type: "service"}); err != nil {
		t.Errorf("checkBody() = %v, want nil", err)
	}
}

func TestCheckBodyInvalidPage(t *testing.T) {
	assertBadRequest(t, checkBody(registry.Page{Limit: -1}))
}

func TestCheckBodyInvalidResourceInfo(t *testing.T) {
	assertBadRequest(t, checkBody(&registry.ResourceInfo{Type: "Not A Type"}))
}

func TestCheckNamespace(t *testing.T) {
	if err := checkNamespace("crucible"); err != nil {
		t.Errorf("checkNamespace() = %v, want nil", err)
	}
}

func TestCheckNamespaceInvalid(t *testing.T) {
	assertBadRequest(t, checkNamespace("Not Valid"))
}

func TestCheckResource(t *testing.T) {
	if err := checkResource("crucible", "machine-default"); err != nil {
		t.Errorf("checkResource() = %v, want nil", err)
	}
}

func TestCheckResourceInvalidNamespace(t *testing.T) {
	assertBadRequest(t, checkResource("Not Valid", "machine-default"))
}

func TestCheckResourceInvalidName(t *testing.T) {
	assertBadRequest(t, checkResource("crucible", "Not Valid"))
}

func TestCheckReleaseCanonical(t *testing.T) {
	got, err := checkRelease("crucible", "machine-default", "v1.2.3")
	if err != nil {
		t.Fatalf("checkRelease() = %v, want nil", err)
	}
	if got != "1.2.3" {
		t.Errorf("checkRelease() = %q, want %q", got, "1.2.3")
	}
}

func TestCheckReleaseInvalidVersion(t *testing.T) {
	_, err := checkRelease("crucible", "machine-default", "1.x")
	assertBadRequest(t, err)
}

func TestCheckReleaseInvalidResource(t *testing.T) {
	_, err := checkRelease("crucible", "Not Valid", "1.0.0")
	assertBadRequest(t, err)
}
