package server

import (
	"net/http"
	"strconv"

	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
)

// Reads the page a list request selects from its query parameters.
//
// Missing parameters leave their fields zero. Fails with an error wrapping
// [registry.ErrInvalidPage] if the limit is not a number or the page is not
// valid.
func parsePage(r *http.Request) (registry.Page, error) {
	query := r.URL.Query()
	page := registry.Page{Cursor: query.Get(registry.ParamCursor)}
	if limit := query.Get(registry.ParamLimit); limit != "" {
		n, err := strconv.Atoi(limit)
		if err != nil {
			return registry.Page{}, crex.Newf(registry.ErrInvalidPage, "page limit %q is not a whole number", limit)
		}
		page.Limit = n
	}
	if err := page.Validate(); err != nil {
		return registry.Page{}, err
	}
	return page, nil
}

// Writes an error response.
//
// Constructs a [registry.Error] with the provided code and message, and
// encodes it with the specified HTTP status code. Then writes the response
// with the [registry.MediaTypeError] media type.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, code registry.ErrorCode, message string, status int) {
	err := &registry.Error{
		Code:    code,
		Message: message,
	}
	httpx.Write(w, registry.MediaTypeError, registry.BodyFormat, status, err)
}

// Handles errors by converting them to appropriate HTTP responses.
//
// Extracts [registry.Error] for proper status code mapping, defaulting to 500
// for other errors or unknown codes. Then writes the error response using the
// appropriate HTTP status code and media type.
func (h *Handler) failWithError(w http.ResponseWriter, r *http.Request, err error) {
	if regErr, ok := err.(*registry.Error); ok {
		status := h.errorCodeToHTTPStatus(regErr.Code)
		h.fail(w, r, regErr.Code, regErr.Message, status)
		return
	}

	// Default to internal server error
	h.fail(w, r, registry.ErrorCodeInternalError, err.Error(), http.StatusInternalServerError)
}

// Maps registry error codes to HTTP status codes.
//
// Provides appropriate HTTP status for each [registry.ErrorCode], defaulting
// to 500 Internal Server Error for unknown codes.
func (h *Handler) errorCodeToHTTPStatus(code registry.ErrorCode) int {
	switch code {
	case registry.ErrorCodeBadRequest:
		return http.StatusBadRequest
	case registry.ErrorCodeUnauthorized:
		return http.StatusUnauthorized
	case registry.ErrorCodeNotFound:
		return http.StatusNotFound
	case registry.ErrorCodeNamespaceExists, registry.ErrorCodeResourceExists,
		registry.ErrorCodeReleaseExists, registry.ErrorCodeReleasePublic, registry.ErrorCodeReleaseSuperseded,
		registry.ErrorCodeNamespaceNotEmpty, registry.ErrorCodeResourceNotEmpty:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
