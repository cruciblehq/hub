package server

import (
	"net/http"

	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/httpx"
)

// Lists one page of namespaces.
//
// The cursor and limit query parameters select the page. Namespaces are
// ordered by name. A page that is not valid fails with a bad request.
func (h *Handler) listNamespaces(w http.ResponseWriter, r *http.Request) {
	page, err := parsePage(r)
	if err != nil {
		h.fail(w, r, registry.ErrorCodeBadRequest, err.Error(), http.StatusBadRequest)
		return
	}
	list, err := h.registry.ListNamespaces(r.Context(), page)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	httpx.Write(w, registry.MediaTypeNamespaceList, registry.BodyFormat, http.StatusOK, list)
}

// Creates the namespace the path names.
//
// The body is a [registry.NamespaceInfo]. Answers 201 with the namespace and
// its path in the Location header. Fails if the namespace exists or its name
// is not valid.
func (h *Handler) createNamespace(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	var info registry.NamespaceInfo
	if err := httpx.DecodeRequest(r, registry.MediaTypeNamespaceInfo, registry.BodyFormat, &info); err != nil {
		h.fail(w, r, registry.ErrorCodeBadRequest, err.Error(), http.StatusBadRequest)
		return
	}

	ns, err := h.registry.CreateNamespace(r.Context(), namespace, info)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}

	w.Header().Set(httpx.HeaderLocation, registry.NamespacePath(ns.Name))
	httpx.Write(w, registry.MediaTypeNamespace, registry.BodyFormat, http.StatusCreated, ns)
}

// Retrieves namespace metadata.
//
// Returns the namespace with its resource count. Returns an error if the
// namespace does not exist.
func (h *Handler) readNamespace(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	ns, err := h.registry.ReadNamespace(r.Context(), namespace)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	httpx.Write(w, registry.MediaTypeNamespace, registry.BodyFormat, http.StatusOK, ns)
}

// Changes the description of a namespace.
//
// The name cannot change. Updating does not affect contained resources or their
// timestamps. Returns an error if the namespace does not exist.
func (h *Handler) updateNamespace(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	var update registry.NamespaceUpdate
	if err := httpx.DecodeRequest(r, registry.MediaTypeNamespaceUpdate, registry.BodyFormat, &update); err != nil {
		h.fail(w, r, registry.ErrorCodeBadRequest, err.Error(), http.StatusBadRequest)
		return
	}

	ns, err := h.registry.UpdateNamespace(r.Context(), namespace, update)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	httpx.Write(w, registry.MediaTypeNamespace, registry.BodyFormat, http.StatusOK, ns)
}

// Permanently removes a namespace.
//
// A namespace that has resources cannot be removed. Removing a namespace that
// does not exist fails.
func (h *Handler) removeNamespace(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	if err := h.registry.RemoveNamespace(r.Context(), namespace); err != nil {
		h.failWithError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
