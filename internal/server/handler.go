package server

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/crex"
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
	logger         *slog.Logger      // Receives errors that clients do not see.
	maxArchiveSize int64             // Most bytes the body of a release creation may have.
}

// Creates a new HTTP handler for the registry.
//
// The endpoints act on reg. Errors that are not a [registry.Error] go to
// logger and reach the client only as an internal error. A nil logger
// discards them. maxArchiveSize is the most bytes the body of a release
// creation may have. Fails with [ErrMissingRegistry] if reg is nil and with
// [ErrInvalidArchiveLimit] if maxArchiveSize is not positive.
func NewHandler(reg registry.Registry, logger *slog.Logger, maxArchiveSize int64) (*Handler, error) {
	if reg == nil {
		return nil, ErrMissingRegistry
	}
	if maxArchiveSize <= 0 {
		return nil, crex.Newf(ErrInvalidArchiveLimit, "archive size limit %d is not a positive number of bytes", maxArchiveSize)
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	h := &Handler{
		mux:            http.NewServeMux(),
		registry:       reg,
		logger:         logger,
		maxArchiveSize: maxArchiveSize,
	}

	// Namespace routes
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternNamespaceList), h.listNamespaces)
	h.mux.HandleFunc(fmt.Sprintf("PUT %s", registry.PatternNamespace), h.createNamespace)
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternNamespace), h.readNamespace)
	h.mux.HandleFunc(fmt.Sprintf("PATCH %s", registry.PatternNamespace), h.updateNamespace)
	h.mux.HandleFunc(fmt.Sprintf("DELETE %s", registry.PatternNamespace), h.removeNamespace)

	// Resource routes
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternResourceList), h.listResources)
	h.mux.HandleFunc(fmt.Sprintf("PUT %s", registry.PatternResource), h.createResource)
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternResource), h.readResource)
	h.mux.HandleFunc(fmt.Sprintf("PATCH %s", registry.PatternResource), h.updateResource)
	h.mux.HandleFunc(fmt.Sprintf("DELETE %s", registry.PatternResource), h.removeResource)

	// Release routes
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternReleaseList), h.listReleases)
	h.mux.HandleFunc(fmt.Sprintf("PUT %s", registry.PatternRelease), h.createRelease)
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternRelease), h.readRelease)
	h.mux.HandleFunc(fmt.Sprintf("DELETE %s", registry.PatternRelease), h.removeRelease)
	h.mux.HandleFunc(fmt.Sprintf("PUT %s", registry.PatternReleasePublic), h.makeReleasePublic)
	h.mux.HandleFunc(fmt.Sprintf("GET %s", registry.PatternArchive), h.downloadArchive)

	return h, nil
}

// Serves HTTP requests by routing them to the appropriate handler methods.
//
// Requests without a valid credential are refused before routing.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.authenticated(r) {
		h.fail(w, r, registry.ErrorCodeUnauthorized, "the request has no valid credential", http.StatusUnauthorized)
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
