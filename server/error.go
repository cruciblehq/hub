package server

import (
	"errors"
	"net/http"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/xhttp"
)

// Message of an error response to a failure whose reason is not public.
const (
	errMsgInternal = "the registry failed while handling the request"
)

// Returns err as the hub logs it.
//
// A failure that already says what failed keeps its description. One that
// reaches the handler with no description is described as the request's.
func describedFailure(err error) error {
	if crex.Description(err) != "" {
		return err
	}
	return crex.From(err).
		Description("cannot handle the request").
		Err()
}

// Answers the request with err, as the [registry.Error] that [Handler.answer]
// gives it, and logs it.
//
// The status follows the code (see [registry.ErrorCode.HTTPStatus]). A refusal
// is the client's fault, so it is logged at info level. Any other failure
// is a failure of the hub, logged at error level for whoever runs it. The
// answer and both records carry the request's identifier.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	e := h.answer(err)
	e.RequestID = xhttp.RequestID(r.Context())
	if e.Code == registry.ErrorCodeInternalError {
		h.logFailure(r, describedFailure(err))
	} else {
		h.logger.Info("request refused",
			"error", err,
			"method", r.Method,
			"path", r.URL.Path,
			xhttp.RequestIDKey, e.RequestID,
		)
	}
	xhttp.Write(w, registry.MediaTypeError, registry.BodyFormat, e.Code.HTTPStatus(), &e)
}

// Returns the [registry.Error] that tells the client about err.
//
// A [registry.Error] with any code but [registry.ErrorCodeInternalError] is a
// refusal of the request, and the client gets it as it is. Any other error is
// a failure of the hub, whose reason goes to the client only when an error of
// the chain is marked public ([crex.PublicReason]), since the client can do
// nothing about the hub's state. A plain message stands in for it
// otherwise.
func (h *Handler) answer(err error) registry.Error {
	var regErr *registry.Error
	if errors.As(err, &regErr) && regErr.Code != registry.ErrorCodeInternalError {
		return *regErr
	}
	if reason, ok := crex.PublicReason(err); ok {
		return registry.Error{
			Code:    registry.ErrorCodeInternalError,
			Message: reason,
		}
	}
	return registry.Error{
		Code:    registry.ErrorCodeInternalError,
		Message: errMsgInternal,
	}
}

// Returns a bad request error whose message is the reason err gives (see
// [crex.Reason]).
func badRequest(err error) *registry.Error {
	return &registry.Error{
		Code:    registry.ErrorCodeBadRequest,
		Message: crex.Reason(err),
	}
}

// Logs err, a failure of the hub while it serves r, for whoever runs the hub.
//
// The record names the method, the path, and r's identifier.
func (h *Handler) logFailure(r *http.Request, err error) {
	crex.LogError(h.logger, err,
		"method", r.Method,
		"path", r.URL.Path,
		xhttp.RequestIDKey, xhttp.RequestID(r.Context()),
	)
}
