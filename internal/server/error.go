package server

import (
	"errors"
	"net/http"

	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/httpx"
)

const (
	errMsgInternal        = "internal error"
	errMsgArchiveTooLarge = "the release body is larger than the limit of %d bytes"
)

// Writes an error response.
//
// Constructs a [registry.Error] with the provided code and message, and
// encodes it with the specified HTTP status code. Then writes the response
// with the [registry.MediaTypeError] media type.
func (h *Handler) fail(w http.ResponseWriter, _ *http.Request, code registry.ErrorCode, message string, status int) {
	err := &registry.Error{
		Code:    code,
		Message: message,
	}
	httpx.Write(w, registry.MediaTypeError, registry.BodyFormat, status, err)
}

// Handles errors by converting them to appropriate HTTP responses.
//
// A [registry.Error] is answered with its code, its message, and the status
// for its code ([registry.ErrorCode.HTTPStatus]). Any other error is logged
// with the request method and path, and the client gets only a fixed internal
// error message, so no internal detail leaks.
func (h *Handler) failWithError(w http.ResponseWriter, r *http.Request, err error) {
	var regErr *registry.Error
	if errors.As(err, &regErr) {
		h.fail(w, r, regErr.Code, regErr.Message, regErr.Code.HTTPStatus())
		return
	}

	h.logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	h.fail(w, r, registry.ErrorCodeInternalError, errMsgInternal, http.StatusInternalServerError)
}
