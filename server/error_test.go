package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/registry"
	"github.com/cruciblehq/crux/xhttp"
)

func newFailingHandler(t *testing.T) *Handler {
	t.Helper()
	h, err := NewHandler(failingRegistry{}, testMaxArchiveSize)
	if err != nil {
		t.Fatalf("NewHandler() = %v", err)
	}
	return h
}

func serveFail(t *testing.T, err error) (*http.Response, *registry.Error) {
	t.Helper()
	h := newFailingHandler(t)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", registry.NamespacePath("crucible"), nil)
	xhttp.WithRequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.fail(w, r, err)
	})).ServeHTTP(w, r)
	resp := w.Result()
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp, decodeError(t, resp)
}

func TestAnswer_Refusal(t *testing.T) {
	h := newFailingHandler(t)

	got := h.answer(&registry.Error{
		Code:    registry.ErrorCodeNotFound,
		Message: "namespace not found",
	})
	if got.Code != registry.ErrorCodeNotFound {
		t.Errorf("Code = %q, want %q", got.Code, registry.ErrorCodeNotFound)
	}
	if got.Message != "namespace not found" {
		t.Errorf("Message = %q, want %q", got.Message, "namespace not found")
	}
}

func TestAnswer_InternalRegistryError(t *testing.T) {
	h := newFailingHandler(t)

	got := h.answer(&registry.Error{
		Code:    registry.ErrorCodeInternalError,
		Message: "disk /var/secret is full",
	})
	if got.Message != errMsgInternal {
		t.Errorf("Message = %q, want %q, so nothing about the hub leaks", got.Message, errMsgInternal)
	}
}

func TestAnswer_PublicReason(t *testing.T) {
	h := newFailingHandler(t)

	got := h.answer(crex.Fail(crex.New("maintenance")).
		Reason("the registry is read only for maintenance").
		Public().
		Err())
	if want := "the registry is read only for maintenance"; got.Message != want {
		t.Errorf("Message = %q, want %q", got.Message, want)
	}
}

func TestFail_Failure(t *testing.T) {
	resp, got := serveFail(t, crex.New("database file is locked"))

	if resp.StatusCode != registry.ErrorCodeInternalError.HTTPStatus() {
		t.Errorf("status = %d, want %d", resp.StatusCode, registry.ErrorCodeInternalError.HTTPStatus())
	}
	if got.Code != registry.ErrorCodeInternalError {
		t.Errorf("Code = %q, want %q", got.Code, registry.ErrorCodeInternalError)
	}
	if got.Message != errMsgInternal {
		t.Errorf("Message = %q, want %q", got.Message, errMsgInternal)
	}
	if want := resp.Header.Get(xhttp.HeaderRequestID); want == "" || got.RequestID != want {
		t.Errorf("RequestID = %q, want %q", got.RequestID, want)
	}
}

func TestFail_Refusal(t *testing.T) {
	resp, got := serveFail(t, &registry.Error{
		Code:    registry.ErrorCodeNotFound,
		Message: "namespace not found",
	})

	if resp.StatusCode != registry.ErrorCodeNotFound.HTTPStatus() {
		t.Errorf("status = %d, want %d", resp.StatusCode, registry.ErrorCodeNotFound.HTTPStatus())
	}
	if got.Code != registry.ErrorCodeNotFound {
		t.Errorf("Code = %q, want %q", got.Code, registry.ErrorCodeNotFound)
	}
	if got.Message != "namespace not found" {
		t.Errorf("Message = %q, want %q", got.Message, "namespace not found")
	}
	if want := resp.Header.Get(xhttp.HeaderRequestID); want == "" || got.RequestID != want {
		t.Errorf("RequestID = %q, want %q", got.RequestID, want)
	}
}

func TestBadRequest(t *testing.T) {
	err := badRequest(crex.Newf(registry.ErrInvalidPage, "page limit %q is not a whole number", "x"))
	if err.Code != registry.ErrorCodeBadRequest {
		t.Errorf("Code = %q, want %q", err.Code, registry.ErrorCodeBadRequest)
	}
	if err.Message != `page limit "x" is not a whole number` {
		t.Errorf("Message = %q, want %q", err.Message, `page limit "x" is not a whole number`)
	}
}
