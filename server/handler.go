package server

import (
	"fmt"
	"net/http"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/xhttp"
)

// Implements HTTP endpoints for the registry API.
//
// The registry implements the API defined in the [registry.Registry] interface,
// exposing endpoints for managing namespaces, resources, and releases. This
// handler routes incoming HTTP requests to the appropriate methods on the
// underlying registry implementation.
type Handler struct {
	mux            *http.ServeMux    // Routes requests to the endpoint methods.
	registry       registry.Registry // Registry the endpoints act on.
	maxArchiveSize int64             // Most bytes the body of a release creation may have.
}

// Creates a new HTTP handler for the registry.
//
// The endpoints act on reg. The hub's failures go to the default logger, and
// reach the client only as an internal error. A release's body can have at most
// maxArchiveSize bytes. A nil reg or a limit that is not positive is a caller
// defect, and fails with [ErrMissingRegistry] or [ErrInvalidArchiveLimit].
func NewHandler(reg registry.Registry, maxArchiveSize int64) (*Handler, error) {
	if reg == nil {
		return nil, crex.Developerf(ErrMissingRegistry, "no registry was given")
	}
	if maxArchiveSize <= 0 {
		return nil, crex.Developerf(ErrInvalidArchiveLimit, "archive size limit %d is not a positive number of bytes", maxArchiveSize)
	}
	h := &Handler{
		mux:            http.NewServeMux(),
		registry:       reg,
		maxArchiveSize: maxArchiveSize,
	}

	// Namespace routes
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternNamespaceList), h.listNamespaces)
	h.mux.HandleFunc(fmt.Sprintf("PUT %s", registry.PatternNamespace), h.createNamespace)
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternNamespace), h.readNamespace)
	h.mux.HandleFunc(fmt.Sprintf("PATCH %s", registry.PatternNamespace), h.updateNamespace)
	h.mux.HandleFunc(fmt.Sprintf("DELETE %s", registry.PatternNamespace), h.deleteNamespace)

	// Resource routes
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternResourceList), h.listResources)
	h.mux.HandleFunc(fmt.Sprintf("PUT %s", registry.PatternResource), h.createResource)
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternResource), h.readResource)
	h.mux.HandleFunc(fmt.Sprintf("PATCH %s", registry.PatternResource), h.updateResource)
	h.mux.HandleFunc(fmt.Sprintf("DELETE %s", registry.PatternResource), h.deleteResource)

	// Release routes
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternReleaseList), h.listReleases)
	h.mux.HandleFunc(fmt.Sprintf("PUT %s", registry.PatternRelease), h.createRelease)
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternRelease), h.readRelease)
	h.mux.HandleFunc(fmt.Sprintf("DELETE %s", registry.PatternRelease), h.deleteRelease)
	h.mux.HandleFunc(fmt.Sprintf("PUT %s", registry.PatternReleasePublic), h.makeReleasePublic)
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternReleaseArchive), h.exportRelease)

	return h, nil
}

// Serves HTTP requests by routing them to the appropriate handler methods.
//
// Every request gets an identifier, and a handler's panic becomes the hub's
// failure. Requests without a valid credential are refused before routing.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	xhttp.WithRequestID(xhttp.Recover(http.HandlerFunc(h.route), h.fail)).ServeHTTP(w, r)
}

// Routes an authenticated request to its handler method.
func (h *Handler) route(w http.ResponseWriter, r *http.Request) {
	if !h.authenticated(r) {
		h.fail(w, r, &registry.Error{
			Code:    registry.ErrorCodeUnauthorized,
			Message: "the request has no valid credential",
		})
		return
	}
	h.mux.ServeHTTP(w, r)
}

// Whether the request carries a valid credential.
//
// Placeholder that accepts every request. Sentinel, Crucible's authentication
// service, will check the bearer token here.
func (h *Handler) authenticated(_ *http.Request) bool {
	return true
}
