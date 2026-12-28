package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/xhttp"
	"github.com/cruciblehq/hub/store"
	_ "modernc.org/sqlite"
)

const testMaxArchiveSize = 1 << 20

type failingRegistry struct {
	registry.Registry
}

func (failingRegistry) ReadNamespace(context.Context, string) (*registry.Namespace, error) {
	return nil, crex.New("database file /var/secret/hub.db is locked")
}

func newTestStore(t *testing.T) *store.SQLStore {
	t.Helper()
	root := t.TempDir()
	db, err := sql.Open("sqlite", fmt.Sprintf("%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate", filepath.Join(root, "hub.db")))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := store.New(context.Background(), db, filepath.Join(root, "archives"))
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	return s
}

func newTestServer(t *testing.T, reg registry.Registry, maxArchiveSize int64) (*httptest.Server, *registry.Client) {
	t.Helper()
	h, err := NewHandler(reg, maxArchiveSize)
	if err != nil {
		t.Fatalf("NewHandler() = %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	client, err := registry.NewClient(reference.MustParseRegistry(srv.URL), nil, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return srv, client
}

func newStoreServer(t *testing.T) (*httptest.Server, *registry.Client) {
	t.Helper()
	return newTestServer(t, newTestStore(t), testMaxArchiveSize)
}

func assertCode(t *testing.T, err error, want registry.ErrorCode) {
	t.Helper()
	var regErr *registry.Error
	if !errors.As(err, &regErr) || regErr.Code != want {
		t.Fatalf("error = %v, want code %s", err, want)
	}
}

func decodeError(t *testing.T, resp *http.Response) *registry.Error {
	t.Helper()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var regErr registry.Error
	if err := codec.Decode(data, &regErr, registry.BodyFormat); err != nil {
		t.Fatalf("decode error body %q: %v", data, err)
	}
	return &regErr
}

func TestNewHandler_MissingRegistry(t *testing.T) {
	_, err := NewHandler(nil, testMaxArchiveSize)
	if !errors.Is(err, ErrMissingRegistry) {
		t.Errorf("NewHandler() = %v, want %v", err, ErrMissingRegistry)
	}
}

func TestNewHandler_ArchiveLimitNotPositive(t *testing.T) {
	_, err := NewHandler(failingRegistry{}, 0)
	if !errors.Is(err, ErrInvalidArchiveLimit) {
		t.Errorf("NewHandler() = %v, want %v", err, ErrInvalidArchiveLimit)
	}
}

func TestHandler_UnknownRoute(t *testing.T) {
	srv, _ := newStoreServer(t)

	resp, err := srv.Client().Get(fmt.Sprintf("%s/unknown", srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestHandler_MethodNotAllowed(t *testing.T) {
	srv, _ := newStoreServer(t)

	resp, err := srv.Client().Post(fmt.Sprintf("%s%s", srv.URL, registry.NamespacePath("crucible")), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusMethodNotAllowed)
	}
}

func TestHandler_InternalErrorHidden(t *testing.T) {
	srv, _ := newTestServer(t, failingRegistry{}, testMaxArchiveSize)

	resp, err := srv.Client().Get(fmt.Sprintf("%s%s", srv.URL, registry.NamespacePath("crucible")))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusInternalServerError)
	}
	regErr := decodeError(t, resp)
	if regErr.Code != registry.ErrorCodeInternalError {
		t.Errorf("Code = %q, want %q", regErr.Code, registry.ErrorCodeInternalError)
	}
	if regErr.Message != errMsgInternal {
		t.Errorf("Message = %q, want %q", regErr.Message, errMsgInternal)
	}
	if want := resp.Header.Get(xhttp.HeaderRequestID); want == "" || regErr.RequestID != want {
		t.Errorf("RequestID = %q, want %q", regErr.RequestID, want)
	}
}
