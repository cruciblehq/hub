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
// )

// // Mock registry implementation for testing.
// //
// // Provides injectable function fields for each Registry method to enable
// // customized behavior in tests. Default implementations return empty results
// // or no-op operations when function fields are nil.
// type mockRegistry struct {
// 	listNamespacesFn  func(ctx context.Context, page registry.Page) (*registry.NamespaceList, error)
// 	createNamespaceFn func(ctx context.Context, namespace string, info registry.NamespaceInfo) (*registry.Namespace, error)
// 	readNamespaceFn   func(ctx context.Context, namespace string) (*registry.Namespace, error)
// 	updateNamespaceFn func(ctx context.Context, namespace string, update registry.NamespaceUpdate) (*registry.Namespace, error)
// 	deleteNamespaceFn func(ctx context.Context, namespace string) error
// 	listResourcesFn   func(ctx context.Context, namespace string, page registry.Page) (*registry.ResourceList, error)
// 	createResourceFn  func(ctx context.Context, namespace string, resource string, info registry.ResourceInfo) (*registry.Resource, error)
// 	readResourceFn    func(ctx context.Context, namespace string, resource string) (*registry.Resource, error)
// 	updateResourceFn  func(ctx context.Context, namespace string, resource string, update registry.ResourceUpdate) (*registry.Resource, error)
// 	deleteResourceFn  func(ctx context.Context, namespace string, resource string) error
// 	listReleasesFn    func(ctx context.Context, namespace string, resource string, page registry.Page) (*registry.ReleaseList, error)
// 	readReleaseFn     func(ctx context.Context, namespace string, resource string, version string) (*registry.Release, error)
//	makeReleasePublicFn func(ctx context.Context, namespace string, resource string, version string) (*registry.Release, error)
// 	deleteReleaseFn   func(ctx context.Context, namespace string, resource string, version string) error
// 	createReleaseFn   func(ctx context.Context, namespace string, resource string, version string, info registry.ReleaseInfo, archive io.Reader) (*registry.Release, error)
// 	downloadArchiveFn func(ctx context.Context, namespace string, resource string, version string) (io.ReadCloser, error)
// }

// func (m *mockRegistry) ListNamespaces(ctx context.Context, page registry.Page) (*registry.NamespaceList, error) {
// 	if m.listNamespacesFn != nil {
// 		return m.listNamespacesFn(ctx, page)
// 	}
// 	return &registry.NamespaceList{Namespaces: []registry.Namespace{}}, nil
// }

// func (m *mockRegistry) CreateNamespace(ctx context.Context, namespace string, info registry.NamespaceInfo) (*registry.Namespace, error) {
// 	if m.createNamespaceFn != nil {
// 		return m.createNamespaceFn(ctx, namespace, info)
// 	}
// 	return &registry.Namespace{Name: namespace, Description: info.Description}, nil
// }

// func (m *mockRegistry) ReadNamespace(ctx context.Context, namespace string) (*registry.Namespace, error) {
// 	if m.readNamespaceFn != nil {
// 		return m.readNamespaceFn(ctx, namespace)
// 	}
// 	return &registry.Namespace{Name: namespace}, nil
// }

// func (m *mockRegistry) UpdateNamespace(ctx context.Context, namespace string, update registry.NamespaceUpdate) (*registry.Namespace, error) {
// 	if m.updateNamespaceFn != nil {
// 		return m.updateNamespaceFn(ctx, namespace, update)
// 	}
// 	return &registry.Namespace{Name: namespace, Description: update.Description}, nil
// }

// func (m *mockRegistry) DeleteNamespace(ctx context.Context, namespace string) error {
// 	if m.deleteNamespaceFn != nil {
// 		return m.deleteNamespaceFn(ctx, namespace)
// 	}
// 	return nil
// }

// func (m *mockRegistry) ListResources(ctx context.Context, namespace string, page registry.Page) (*registry.ResourceList, error) {
// 	if m.listResourcesFn != nil {
// 		return m.listResourcesFn(ctx, namespace, page)
// 	}
// 	return &registry.ResourceList{Resources: []registry.Resource{}}, nil
// }

// func (m *mockRegistry) CreateResource(ctx context.Context, namespace string, resource string, info registry.ResourceInfo) (*registry.Resource, error) {
// 	if m.createResourceFn != nil {
// 		return m.createResourceFn(ctx, namespace, resource, info)
// 	}
// 	return &registry.Resource{Namespace: namespace, Name: resource, Type: info.Type, Description: info.Description}, nil
// }

// func (m *mockRegistry) ReadResource(ctx context.Context, namespace string, resource string) (*registry.Resource, error) {
// 	if m.readResourceFn != nil {
// 		return m.readResourceFn(ctx, namespace, resource)
// 	}
// 	return &registry.Resource{Namespace: namespace, Name: resource}, nil
// }

// func (m *mockRegistry) UpdateResource(ctx context.Context, namespace string, resource string, update registry.ResourceUpdate) (*registry.Resource, error) {
// 	if m.updateResourceFn != nil {
// 		return m.updateResourceFn(ctx, namespace, resource, update)
// 	}
// 	return &registry.Resource{Namespace: namespace, Name: resource, Description: update.Description}, nil
// }

// func (m *mockRegistry) DeleteResource(ctx context.Context, namespace string, resource string) error {
// 	if m.deleteResourceFn != nil {
// 		return m.deleteResourceFn(ctx, namespace, resource)
// 	}
// 	return nil
// }

// func (m *mockRegistry) ListReleases(ctx context.Context, namespace string, resource string, page registry.Page) (*registry.ReleaseList, error) {
// 	if m.listReleasesFn != nil {
// 		return m.listReleasesFn(ctx, namespace, resource, page)
// 	}
// 	return &registry.ReleaseList{Releases: []registry.Release{}}, nil
// }

// func (m *mockRegistry) ReadRelease(ctx context.Context, namespace string, resource string, version string) (*registry.Release, error) {
// 	if m.readReleaseFn != nil {
// 		return m.readReleaseFn(ctx, namespace, resource, version)
// 	}
// 	return &registry.Release{Namespace: namespace, Resource: resource, Version: version}, nil
// }

// func (m *mockRegistry) MakeReleasePublic(ctx context.Context, namespace string, resource string, version string) (*registry.Release, error) {
// 	if m.makeReleasePublicFn != nil {
// 		return m.makeReleasePublicFn(ctx, namespace, resource, version)
// 	}
// 	return &registry.Release{Namespace: namespace, Resource: resource, Version: version, Public: true}, nil
// }

// func (m *mockRegistry) DeleteRelease(ctx context.Context, namespace string, resource string, version string) error {
// 	if m.deleteReleaseFn != nil {
// 		return m.deleteReleaseFn(ctx, namespace, resource, version)
// 	}
// 	return nil
// }

// func (m *mockRegistry) CreateRelease(ctx context.Context, namespace string, resource string, version string, info registry.ReleaseInfo, archive io.Reader) (*registry.Release, error) {
// 	if m.createReleaseFn != nil {
// 		return m.createReleaseFn(ctx, namespace, resource, version, info, archive)
// 	}
// 	return &registry.Release{Namespace: namespace, Resource: resource, Version: version}, nil
// }

// func (m *mockRegistry) DownloadArchive(ctx context.Context, namespace string, resource string, version string) (io.ReadCloser, error) {
// 	if m.downloadArchiveFn != nil {
// 		return m.downloadArchiveFn(ctx, namespace, resource, version)
// 	}
// 	return io.NopCloser(strings.NewReader("mock archive data")), nil
// }

// func TestContentNegotiationJSON(t *testing.T) {
// 	mock := &mockRegistry{}
// 	handler := NewHandler(mock)

// 	req := httptest.NewRequest("GET", "/namespaces", nil)
// 	req.Header.Set("Accept", "application/json")
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	contentType := w.Header().Get("Content-Type")
// 	if !strings.Contains(contentType, "+json") {
// 		t.Errorf("expected JSON content type, got %s", contentType)
// 	}
// }

// func TestInvalidContentType(t *testing.T) {
// 	mock := &mockRegistry{}
// 	handler := NewHandler(mock)

// 	body := `{"description":"test"}`
// 	req := httptest.NewRequest("PUT", "/namespaces/test", bytes.NewBufferString(body))
// 	req.Header.Set("Content-Type", "application/json")
// 	req.Header.Set("Accept", "application/json")
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusBadRequest {
// 		t.Errorf("expected status 400, got %d", w.Code)
// 	}
// }

// func TestNotFound(t *testing.T) {
// 	mock := &mockRegistry{
// 		readNamespaceFn: func(ctx context.Context, namespace string) (*registry.Namespace, error) {
// 			return nil, &registry.Error{
// 				Code:    registry.ErrorCodeNotFound,
// 				Message: "namespace not found",
// 			}
// 		},
// 	}

// 	handler := NewHandler(mock)
// 	req := httptest.NewRequest("GET", "/namespaces/nonexistent", nil)
// 	req.Header.Set("Accept", "application/json")
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusNotFound {
// 		t.Errorf("expected status 404, got %d", w.Code)
// 	}
// }

// func TestInternalServerError(t *testing.T) {
// 	mock := &mockRegistry{
// 		readNamespaceFn: func(ctx context.Context, namespace string) (*registry.Namespace, error) {
// 			return nil, &registry.Error{
// 				Code:    registry.ErrorCodeInternalError,
// 				Message: "internal error",
// 			}
// 		},
// 	}

// 	handler := NewHandler(mock)
// 	req := httptest.NewRequest("GET", "/namespaces/test", nil)
// 	req.Header.Set("Accept", "application/json")
// 	w := httptest.NewRecorder()

// 	handler.ServeHTTP(w, req)

// 	if w.Code != http.StatusInternalServerError {
// 		t.Errorf("expected status 500, got %d", w.Code)
// 	}
// }
