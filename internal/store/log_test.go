package store

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/cruciblehq/utils-go/crex"
)

func TestLogFailure(t *testing.T) {
	var logs bytes.Buffer
	s := &SQLStore{logger: slog.New(slog.NewTextHandler(&logs, nil))}

	s.logFailure(descRemoveArchive, recoveryOrphans, crex.New("permission denied"), "path", "/archives/a.tar.zst")
	if !strings.Contains(logs.String(), "level=ERROR") {
		t.Errorf("log = %q, want the failure at error level", logs.String())
	}
	if !strings.Contains(logs.String(), "permission denied") {
		t.Errorf("log = %q, want the reason", logs.String())
	}
	if !strings.Contains(logs.String(), "path=/archives/a.tar.zst") {
		t.Errorf("log = %q, want the path", logs.String())
	}
}
