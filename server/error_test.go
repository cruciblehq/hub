package server

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/registry"
)

func newLoggingHandler(t *testing.T, logs *bytes.Buffer) *Handler {
	t.Helper()
	h, err := NewHandler(failingRegistry{}, slog.New(slog.NewTextHandler(logs, nil)), testMaxArchiveSize)
	if err != nil {
		t.Fatalf("NewHandler() = %v", err)
	}
	return h
}

func TestAnswer_Refusal(t *testing.T) {
	var logs bytes.Buffer
	h := newLoggingHandler(t, &logs)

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
	var logs bytes.Buffer
	h := newLoggingHandler(t, &logs)

	got := h.answer(&registry.Error{
		Code:    registry.ErrorCodeInternalError,
		Message: "disk /var/secret is full",
	})
	if got.Message != errMsgInternal {
		t.Errorf("Message = %q, want %q, so nothing about the hub leaks", got.Message, errMsgInternal)
	}
}

func TestAnswer_PublicReason(t *testing.T) {
	var logs bytes.Buffer
	h := newLoggingHandler(t, &logs)

	got := h.answer(crex.Fail(crex.New("maintenance")).
		Reason("the registry is read only for maintenance").
		Public().
		Err())
	if want := "the registry is read only for maintenance"; got.Message != want {
		t.Errorf("Message = %q, want %q", got.Message, want)
	}
}

func TestFail_LogsFailure(t *testing.T) {
	var logs bytes.Buffer
	h := newLoggingHandler(t, &logs)
	r := httptest.NewRequest("GET", registry.NamespacePath("crucible"), nil)
	w := httptest.NewRecorder()

	h.fail(w, r, crex.New("database file is locked"))
	out := logs.String()
	if !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "database file is locked") {
		t.Errorf("log = %q, want the failure at error level", out)
	}
	if w.Code != registry.ErrorCodeInternalError.HTTPStatus() {
		t.Errorf("status = %d, want %d", w.Code, registry.ErrorCodeInternalError.HTTPStatus())
	}
}

func TestFail_LogsRefusalAsInfo(t *testing.T) {
	var logs bytes.Buffer
	h := newLoggingHandler(t, &logs)
	r := httptest.NewRequest("GET", registry.NamespacePath("crucible"), nil)

	h.fail(httptest.NewRecorder(), r, &registry.Error{
		Code:    registry.ErrorCodeNotFound,
		Message: "namespace not found",
	})
	if out := logs.String(); !strings.Contains(out, "level=INFO") {
		t.Errorf("log = %q, want the refusal at info level", out)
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

func TestLogFailure(t *testing.T) {
	var logs bytes.Buffer
	h := newLoggingHandler(t, &logs)
	r := httptest.NewRequest("GET", registry.ReleaseArchivePath("crucible", "hub", "1.0.0"), nil)

	const recovery = "The client can download the archive again."
	h.logFailure(r, crex.From(crex.New("connection reset")).
		Description("cannot send the archive").
		Recovery(recovery).
		Err())
	if !strings.Contains(logs.String(), recovery) {
		t.Errorf("log = %q, want the recovery", logs.String())
	}
	if !strings.Contains(logs.String(), registry.ReleaseArchivePath("crucible", "hub", "1.0.0")) {
		t.Errorf("log = %q, want the request path", logs.String())
	}
}
