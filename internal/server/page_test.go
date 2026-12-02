package server

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/spec/registry"
)

func TestParsePage_NoParameters(t *testing.T) {
	page, err := parsePage(httptest.NewRequest("GET", "/namespaces", nil))
	if err != nil {
		t.Fatal(err)
	}
	if page != (registry.Page{}) {
		t.Errorf("page = %+v, want zero", page)
	}
}

func TestParsePage_CursorAndLimit(t *testing.T) {
	page, err := parsePage(httptest.NewRequest("GET", "/namespaces?cursor=abc&limit=5", nil))
	if err != nil {
		t.Fatal(err)
	}
	if page.Cursor != "abc" {
		t.Errorf("Cursor = %q, want %q", page.Cursor, "abc")
	}
	if page.Limit != 5 {
		t.Errorf("Limit = %d, want 5", page.Limit)
	}
}

func TestParsePage_LimitNotANumber(t *testing.T) {
	_, err := parsePage(httptest.NewRequest("GET", "/namespaces?limit=ten", nil))
	if !errors.Is(err, registry.ErrInvalidPage) {
		t.Errorf("parsePage() = %v, want %v", err, registry.ErrInvalidPage)
	}
}

func TestParsePage_LimitAboveMax(t *testing.T) {
	_, err := parsePage(httptest.NewRequest("GET", "/namespaces?limit=1001", nil))
	if !errors.Is(err, registry.ErrInvalidPage) {
		t.Errorf("parsePage() = %v, want %v", err, registry.ErrInvalidPage)
	}
}

func TestParsePage_NegativeLimit(t *testing.T) {
	_, err := parsePage(httptest.NewRequest("GET", "/namespaces?limit=-1", nil))
	if !errors.Is(err, registry.ErrInvalidPage) {
		t.Errorf("parsePage() = %v, want %v", err, registry.ErrInvalidPage)
	}
}
