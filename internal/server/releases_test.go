package server

// import (
// 	"bytes"
// 	"context"
// 	"io"
// 	"net/http"
// 	"net/http/httptest"
// 	"strings"
// 	"testing"

// 	"github.com/cruciblehq/spec/registry"
// 	"github.com/cruciblehq/utils-go/httpx"
// )

// func TestListReleases(t *testing.T) {
// 	mock := &mockRegistry{
// 		listReleasesFn: func(ctx context.Context, namespace string, resource string, page registry.Page) (*registry.ReleaseList, error) {
// 			return &registry.ReleaseList{
// 				Releases: []registry.Release{
// 					{Version: "1.0.0"},
// 				},
// 			}, nil
// 		},
// 	}

// 	handler := NewHandler(mock)
// 	req := httptest.NewRequest("GET", "/namespaces/test/resources/widget/releases", nil)
// 	req.Header.Set("Accept", "application/json")
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusOK {
// 		t.Errorf("expected status 200, got %d", w.Code)
// 	}

// 	if !strings.Contains(w.Body.String(), "1.0.0") {
// 		t.Errorf("expected response to contain version")
// 	}
// }

// func TestReadRelease(t *testing.T) {
// 	mock := &mockRegistry{
// 		readReleaseFn: func(ctx context.Context, namespace string, resource string, version string) (*registry.Release, error) {
// 			return &registry.Release{
// 				Namespace: namespace,
// 				Resource:  resource,
// 				Version:   version,
// 				CreatedAt: 1234567890,
// 			}, nil
// 		},
// 	}

// 	handler := NewHandler(mock)
// 	req := httptest.NewRequest("GET", "/namespaces/test/resources/widget/releases/1.0.0", nil)
// 	req.Header.Set("Accept", "application/json")
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusOK {
// 		t.Errorf("expected status 200, got %d", w.Code)
// 	}

// 	if !strings.Contains(w.Body.String(), "1.0.0") {
// 		t.Errorf("expected response to contain version")
// 	}
// }

// func TestMakeReleasePublic(t *testing.T) {
// 	mock := &mockRegistry{
// 		makeReleasePublicFn: func(ctx context.Context, namespace string, resource string, version string) (*registry.Release, error) {
// 			return &registry.Release{
// 				Namespace: namespace,
// 				Resource:  resource,
// 				Version:   version,
// 				Public:    true,
// 				UpdatedAt: 1234567890,
// 			}, nil
// 		},
// 	}

// 	handler := NewHandler(mock)
// 	req := httptest.NewRequest("PUT", "/namespaces/test/resources/widget/releases/1.0.0", body)
// 	req.Header.Set("Content-Type", "application/vnd.crucible.archive.v0")
// 	req.Header.Set("Accept", "application/json")
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusOK {
// 		t.Errorf("expected status 200, got %d", w.Code)
// 	}
// }

// func TestDeleteRelease(t *testing.T) {
// 	mock := &mockRegistry{
// 		deleteReleaseFn: func(ctx context.Context, namespace string, resource string, version string) error {
// 			return nil
// 		},
// 	}

// 	handler := NewHandler(mock)
// 	req := httptest.NewRequest("DELETE", "/namespaces/test/resources/widget/releases/1.0.0", nil)
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusNoContent {
// 		t.Errorf("expected status 204, got %d", w.Code)
// 	}
// }

// func TestCreateRelease(t *testing.T) {
// 	mock := &mockRegistry{
// 		createReleaseFn: func(ctx context.Context, namespace string, resource string, version string, info registry.ReleaseInfo, archive io.Reader) (*registry.Release, error) {
// 			return &registry.Release{Namespace: namespace, Resource: resource, Version: version}, nil
// 		},
// 	}

// 	handler := NewHandler(mock)
// 	var body bytes.Buffer
// 	mw := httpx.NewMultipartWriter(&body, registry.MediaTypeReleaseInfo, registry.BodyFormat)
// 	if err := mw.Write(registry.ReleaseInfo{}, registry.MediaTypeArchive, strings.NewReader("archive data")); err != nil {
// 		t.Fatal(err)
// 	}
// 	req := httptest.NewRequest("PUT", "/namespaces/test/resources/widget/releases/1.0.0", &body)
// 	req.Header.Set("Content-Type", mw.ContentType())
// 	req.Header.Set("Accept", "application/json")
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusCreated {
// 		t.Errorf("expected status 201, got %d", w.Code)
// 	}

// 	location := w.Header().Get("Location")
// 	if !strings.Contains(location, "/releases/1.0.0") {
// 		t.Errorf("expected Location header with release path, got %s", location)
// 	}
// }

// func TestDownloadArchive(t *testing.T) {
// 	mock := &mockRegistry{
// 		downloadArchiveFn: func(ctx context.Context, namespace string, resource string, version string) (io.ReadCloser, error) {
// 			return io.NopCloser(strings.NewReader("archive data")), nil
// 		},
// 	}

// 	handler := NewHandler(mock)
// 	req := httptest.NewRequest("GET", "/namespaces/test/resources/widget/releases/1.0.0/archive", nil)
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusOK {
// 		t.Errorf("expected status 200, got %d", w.Code)
// 	}

// 	contentType := w.Header().Get("Content-Type")
// 	if contentType != string(registry.MediaTypeArchive) {
// 		t.Errorf("expected Content-Type %s, got %s", registry.MediaTypeArchive, contentType)
// 	}

// 	contentDisposition := w.Header().Get("Content-Disposition")
// 	if !strings.Contains(contentDisposition, "widget-1.0.0.tar.zst") {
// 		t.Errorf("expected Content-Disposition with filename, got %s", contentDisposition)
// 	}

// 	if w.Body.String() != "archive data" {
// 		t.Errorf("expected archive data in response body")
// 	}
// }

// func TestDownloadArchiveNotFound(t *testing.T) {
// 	mock := &mockRegistry{
// 		downloadArchiveFn: func(ctx context.Context, namespace string, resource string, version string) (io.ReadCloser, error) {
// 			return nil, &registry.Error{
// 				Code:    registry.ErrorCodeNotFound,
// 				Message: "archive not found",
// 			}
// 		},
// 	}

// 	handler := NewHandler(mock)
// 	req := httptest.NewRequest("GET", "/namespaces/test/resources/widget/releases/1.0.0/archive", nil)
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusNotFound {
// 		t.Errorf("expected status 404, got %d", w.Code)
// 	}
// }
