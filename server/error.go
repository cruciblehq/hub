package server

import (
	"errors"
	"net/http"

	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
)

const (
	errMsgInternal        = "the registry failed while handling the request"
	errMsgArchiveTooLarge = "the release body is larger than the limit of %d bytes"
	errMsgUnauthorized    = "the request has no valid credential"
	recoveryDownload      = "The client can download the archive again. If it keeps failing, check that the archive file can be read."
)

// Answers the request with err, as the [registry.Error] that [Handler.answer]
// gives it, and logs it.
//
// The status follows the code (see [registry.ErrorCode.HTTPStatus]). A refusal
// is the fault of the client, so it is logged at info level. Any other failure
// is a failure of the hub, logged at error level for whoever runs it. The
// answer and both records carry the identifier of the request.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	e := h.answer(err)
	e.RequestID = httpx.RequestID(r.Context())
	if e.Code == registry.ErrorCodeInternalError {
		h.logFailure(r, crex.From(err).
			Description("cannot handle the request").
			Err())
	} else {
		h.logger.Info("request refused",
			"error", err,
			"method", r.Method,
			"path", r.URL.Path,
			httpx.RequestIDKey, e.RequestID,
		)
	}
	httpx.Write(w, registry.MediaTypeError, registry.BodyFormat, e.Code.HTTPStatus(), &e)
}

// Returns the [registry.Error] that tells the client about err.
//
// A [registry.Error] with any code but [registry.ErrorCodeInternalError] is a
// refusal of the request, and the client gets it as it is. Any other error is
// a failure of the hub, whose reason goes to the client only when an error of
// the chain is marked public ([crex.PublicReason]), since the client can do
// nothing about the state of the hub. A plain message stands in for it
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
// The record names the method, the path, and the identifier of r.
func (h *Handler) logFailure(r *http.Request, err error) {
	crex.LogError(h.logger, err,
		"method", r.Method,
		"path", r.URL.Path,
		httpx.RequestIDKey, httpx.RequestID(r.Context()),
	)
}
