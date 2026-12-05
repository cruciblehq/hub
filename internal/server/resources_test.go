package server

import (
	"context"
	"testing"

	"github.com/cruciblehq/spec/registry"
)

func newNamespaceClient(t *testing.T) *registry.Client {
	t.Helper()
	_, client := newStoreServer(t)
	if _, err := client.CreateNamespace(context.Background(), "crucible", registry.NamespaceInfo{}); err != nil {
		t.Fatalf("create namespace: %v", err)
	}
	return client
}

func TestCreateResource(t *testing.T) {
	client := newNamespaceClient(t)

	res, err := client.CreateResource(context.Background(), "crucible", "machine-default", registry.ResourceInfo{
		Type:        "machine",
		Description: "default machine",
	})
	if err != nil {
		t.Fatalf("CreateResource() = %v", err)
	}
	if res.Name != "machine-default" {
		t.Errorf("Name = %q, want %q", res.Name, "machine-default")
	}
	if res.Type != "machine" {
		t.Errorf("Type = %q, want %q", res.Type, "machine")
	}
	if res.Description != "default machine" {
		t.Errorf("Description = %q, want %q", res.Description, "default machine")
	}
}

func TestCreateResource_Exists(t *testing.T) {
	client := newNamespaceClient(t)
	ctx := context.Background()
	if _, err := client.CreateResource(ctx, "crucible", "machine-default", registry.ResourceInfo{Type: "machine"}); err != nil {
		t.Fatal(err)
	}

	_, err := client.CreateResource(ctx, "crucible", "machine-default", registry.ResourceInfo{Type: "machine"})
	assertCode(t, err, registry.ErrorCodeResourceExists)
}

func TestCreateResource_NamespaceNotFound(t *testing.T) {
	_, client := newStoreServer(t)

	_, err := client.CreateResource(context.Background(), "crucible", "machine-default", registry.ResourceInfo{Type: "machine"})
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestReadResource(t *testing.T) {
	client := newNamespaceClient(t)
	ctx := context.Background()
	if _, err := client.CreateResource(ctx, "crucible", "machine-default", registry.ResourceInfo{Type: "machine"}); err != nil {
		t.Fatal(err)
	}

	res, err := client.ReadResource(ctx, "crucible", "machine-default")
	if err != nil {
		t.Fatalf("ReadResource() = %v", err)
	}
	if res.Namespace != "crucible" {
		t.Errorf("Namespace = %q, want %q", res.Namespace, "crucible")
	}
	if res.LatestVersion != nil {
		t.Errorf("LatestVersion = %q, want nil", *res.LatestVersion)
	}
}

func TestReadResource_NotFound(t *testing.T) {
	client := newNamespaceClient(t)

	_, err := client.ReadResource(context.Background(), "crucible", "machine-default")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestUpdateResource(t *testing.T) {
	client := newNamespaceClient(t)
	ctx := context.Background()
	if _, err := client.CreateResource(ctx, "crucible", "machine-default", registry.ResourceInfo{
		Type:        "machine",
		Description: "old",
	}); err != nil {
		t.Fatal(err)
	}

	res, err := client.UpdateResource(ctx, "crucible", "machine-default", registry.ResourceUpdate{Description: "new"})
	if err != nil {
		t.Fatalf("UpdateResource() = %v", err)
	}
	if res.Description != "new" {
		t.Errorf("Description = %q, want %q", res.Description, "new")
	}
}

func TestUpdateResource_NotFound(t *testing.T) {
	client := newNamespaceClient(t)

	_, err := client.UpdateResource(context.Background(), "crucible", "machine-default", registry.ResourceUpdate{})
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveResource(t *testing.T) {
	client := newNamespaceClient(t)
	ctx := context.Background()
	if _, err := client.CreateResource(ctx, "crucible", "machine-default", registry.ResourceInfo{Type: "machine"}); err != nil {
		t.Fatal(err)
	}

	if err := client.RemoveResource(ctx, "crucible", "machine-default"); err != nil {
		t.Fatalf("RemoveResource() = %v", err)
	}
	_, err := client.ReadResource(ctx, "crucible", "machine-default")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveResource_NotFound(t *testing.T) {
	client := newNamespaceClient(t)

	err := client.RemoveResource(context.Background(), "crucible", "machine-default")
	assertCode(t, err, registry.ErrorCodeNotFound)
}

func TestRemoveResource_NotEmpty(t *testing.T) {
	_, client := newResourceServer(t, testMaxArchiveSize)
	createRelease(t, client, "1.0.0")

	err := client.RemoveResource(context.Background(), "crucible", "machine-default")
	assertCode(t, err, registry.ErrorCodeResourceNotEmpty)
}

func TestListResources(t *testing.T) {
	client := newNamespaceClient(t)
	ctx := context.Background()
	if _, err := client.CreateResource(ctx, "crucible", "alpha", registry.ResourceInfo{Type: "machine"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CreateResource(ctx, "crucible", "beta", registry.ResourceInfo{Type: "machine"}); err != nil {
		t.Fatal(err)
	}

	first, err := client.ListResources(ctx, "crucible", registry.Page{Limit: 1})
	if err != nil {
		t.Fatalf("ListResources() = %v", err)
	}
	if len(first.Resources) != 1 || first.Resources[0].Name != "alpha" {
		t.Fatalf("first page = %+v, want alpha", first.Resources)
	}

	second, err := client.ListResources(ctx, "crucible", registry.Page{
		Cursor: first.NextCursor,
		Limit:  1,
	})
	if err != nil {
		t.Fatalf("ListResources() = %v", err)
	}
	if len(second.Resources) != 1 || second.Resources[0].Name != "beta" {
		t.Fatalf("second page = %+v, want beta", second.Resources)
	}
	if second.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", second.NextCursor)
	}
}

func TestListResources_NamespaceNotFound(t *testing.T) {
	_, client := newStoreServer(t)

	_, err := client.ListResources(context.Background(), "crucible", registry.Page{})
	assertCode(t, err, registry.ErrorCodeNotFound)
}
