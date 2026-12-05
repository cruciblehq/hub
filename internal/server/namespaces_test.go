package server

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/cruciblehq/spec/registry"
)

func TestCreateNamespace(t *testing.T) {
	_, client := newStoreServer(t)

	ns, err := client.CreateNamespace(context.Background(), "crucible", registry.NamespaceInfo{Description: "core"})
	if err != nil {
		t.Fatalf("CreateNamespace() = %v", err)
	}
	if ns.Name != "crucible" {
		t.Errorf("Name = %q, want %q", ns.Name, "crucible")
	}
	if ns.Description != "core" {
		t.Errorf("Description = %q, want %q", ns.Description, "core")
	}
}

func TestCreateNamespace_Exists(t *testing.T) {
	_, client := newStoreServer(t)
	ctx := context.Background()
	if _, err := client.CreateNamespace(ctx, "crucible", registry.NamespaceInfo{}); err != nil {
		t.Fatal(err)
	}

	_, err := client.CreateNamespace(ctx, "crucible", registry.NamespaceInfo{})
	assertCode(t, err, registry.ErrorCodeNamespaceExists)
}

func TestCreateNamespace_InvalidName(t *testing.T) {
	_, client := newStoreServer(t)

	_, err := client.CreateNamespace(context.Background(), "Not_Valid", registry.NamespaceInfo{})
	assertCode(t, err, registry.ErrorCodeBadRequest)
}

func TestReadNamespace(t *testing.T) {
	_, client := newStoreServer(t)
	ctx := context.Background()
	if _, err := client.CreateNamespace(ctx, "crucible", registry.NamespaceInfo{Description: "core"}); err != nil {
		t.Fatal(err)
	}

	ns, err := client.ReadNamespace(ctx, "crucible")
	if err != nil {
		t.Fatalf("ReadNamespace() = %v", err)
	}
	if ns.Description != "core" {
		t.Errorf("Description = %q, want %q", ns.Description, "core")
	}
}

func TestReadNamespace_NotFound(t *testing.T) {
	_, client := newStoreServer(t)

	_, err := client.ReadNamespace(context.Background(), "crucible")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestUpdateNamespace(t *testing.T) {
	_, client := newStoreServer(t)
	ctx := context.Background()
	if _, err := client.CreateNamespace(ctx, "crucible", registry.NamespaceInfo{Description: "old"}); err != nil {
		t.Fatal(err)
	}

	ns, err := client.UpdateNamespace(ctx, "crucible", registry.NamespaceUpdate{Description: "new"})
	if err != nil {
		t.Fatalf("UpdateNamespace() = %v", err)
	}
	if ns.Description != "new" {
		t.Errorf("Description = %q, want %q", ns.Description, "new")
	}
}

func TestUpdateNamespace_NotFound(t *testing.T) {
	_, client := newStoreServer(t)

	_, err := client.UpdateNamespace(context.Background(), "crucible", registry.NamespaceUpdate{})
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveNamespace(t *testing.T) {
	_, client := newStoreServer(t)
	ctx := context.Background()
	if _, err := client.CreateNamespace(ctx, "crucible", registry.NamespaceInfo{}); err != nil {
		t.Fatal(err)
	}

	if err := client.RemoveNamespace(ctx, "crucible"); err != nil {
		t.Fatalf("RemoveNamespace() = %v", err)
	}
	_, err := client.ReadNamespace(ctx, "crucible")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveNamespace_NotFound(t *testing.T) {
	_, client := newStoreServer(t)

	err := client.RemoveNamespace(context.Background(), "crucible")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveNamespace_NotEmpty(t *testing.T) {
	_, client := newStoreServer(t)
	ctx := context.Background()
	if _, err := client.CreateNamespace(ctx, "crucible", registry.NamespaceInfo{}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CreateResource(ctx, "crucible", "machine-default", registry.ResourceInfo{Type: "machine"}); err != nil {
		t.Fatal(err)
	}

	err := client.RemoveNamespace(ctx, "crucible")
	assertCode(t, err, registry.ErrorCodeNamespaceNotEmpty)
}

func TestListNamespaces(t *testing.T) {
	_, client := newStoreServer(t)
	ctx := context.Background()
	if _, err := client.CreateNamespace(ctx, "alpha", registry.NamespaceInfo{}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CreateNamespace(ctx, "beta", registry.NamespaceInfo{}); err != nil {
		t.Fatal(err)
	}

	first, err := client.ListNamespaces(ctx, registry.Page{Limit: 1})
	if err != nil {
		t.Fatalf("ListNamespaces() = %v", err)
	}
	if len(first.Namespaces) != 1 || first.Namespaces[0].Name != "alpha" {
		t.Fatalf("first page = %+v, want alpha", first.Namespaces)
	}
	if first.NextCursor == "" {
		t.Fatal("NextCursor = \"\", want a cursor")
	}

	second, err := client.ListNamespaces(ctx, registry.Page{
		Cursor: first.NextCursor,
		Limit:  1,
	})
	if err != nil {
		t.Fatalf("ListNamespaces() = %v", err)
	}
	if len(second.Namespaces) != 1 || second.Namespaces[0].Name != "beta" {
		t.Fatalf("second page = %+v, want beta", second.Namespaces)
	}
	if second.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", second.NextCursor)
	}
}

func TestListNamespaces_BadLimit(t *testing.T) {
	srv, _ := newStoreServer(t)

	resp, err := srv.Client().Get(fmt.Sprintf("%s%s?%s=ten", srv.URL, registry.PatternNamespaceList, registry.ParamLimit))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
	if regErr := decodeError(t, resp); regErr.Code != registry.ErrorCodeBadRequest {
		t.Errorf("Code = %q, want %q", regErr.Code, registry.ErrorCodeBadRequest)
	}
}
