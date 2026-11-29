package server

import (
	"net/http"

	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/httpx"
)

// Lists one page of the resources in a namespace.
//
// The cursor and limit query parameters select the page. Resources are
// ordered by name. A page that is not valid fails with a bad request. Fails
// if the namespace does not exist.
func (h *Handler) listResources(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	page, err := parsePage(r)
	if err != nil {
		h.fail(w, r, registry.ErrorCodeBadRequest, err.Error(), http.StatusBadRequest)
		return
	}
	list, err := h.registry.ListResources(r.Context(), namespace, page)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	httpx.Write(w, registry.MediaTypeResourceList, registry.BodyFormat, http.StatusOK, list)
}

// Creates the resource the path names.
//
// The body is a [registry.ResourceInfo]. Answers 201 with the resource and
// its path in the Location header. Fails if the resource exists, the
// namespace does not exist, or a name is not valid.
func (h *Handler) createResource(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	var info registry.ResourceInfo
	if err := httpx.DecodeRequest(r, registry.MediaTypeResourceInfo, registry.BodyFormat, &info); err != nil {
		h.fail(w, r, registry.ErrorCodeBadRequest, err.Error(), http.StatusBadRequest)
		return
	}

	res, err := h.registry.CreateResource(r.Context(), namespace, resource, info)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}

	w.Header().Set(httpx.HeaderLocation, registry.ResourcePath(namespace, res.Name))
	httpx.Write(w, registry.MediaTypeResource, registry.BodyFormat, http.StatusCreated, res)
}

// Retrieves resource metadata.
//
// Returns the resource with its release count and the version of its highest
// public release. Returns an error if the namespace or resource does not exist.
func (h *Handler) readResource(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	res, err := h.registry.ReadResource(r.Context(), namespace, resource)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	httpx.Write(w, registry.MediaTypeResource, registry.BodyFormat, http.StatusOK, res)
}

// Changes the description of a resource.
//
// The name and type cannot change. Returns an error if the namespace or
// resource does not exist.
func (h *Handler) updateResource(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	var update registry.ResourceUpdate
	if err := httpx.DecodeRequest(r, registry.MediaTypeResourceUpdate, registry.BodyFormat, &update); err != nil {
		h.fail(w, r, registry.ErrorCodeBadRequest, err.Error(), http.StatusBadRequest)
		return
	}

	res, err := h.registry.UpdateResource(r.Context(), namespace, resource, update)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	httpx.Write(w, registry.MediaTypeResource, registry.BodyFormat, http.StatusOK, res)
}

// Permanently deletes a resource.
//
// A resource that has releases cannot be deleted. Deleting a resource that
// does not exist fails.
func (h *Handler) deleteResource(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	if err := h.registry.DeleteResource(r.Context(), namespace, resource); err != nil {
		h.failWithError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
