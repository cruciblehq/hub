package store

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

var errTestRemove = crex.New("test remove")

func TestStoreFailure(t *testing.T) {
	cause := crex.Systemf(errTestRemove, "file %s could not be removed", "/archives/a.tar.zst")

	err := storeFailure(descRemoveArchive, recoveryOrphans, cause)
	if !errors.Is(err, errTestRemove) {
		t.Errorf("errors.Is(%v, errTestRemove) = false, want true", err)
	}
	if got := crex.Description(err); got != descRemoveArchive {
		t.Errorf("Description = %q, want %q", got, descRemoveArchive)
	}
	if got := crex.Recovery(err); got != recoveryOrphans {
		t.Errorf("Recovery = %q, want %q", got, recoveryOrphans)
	}
	if got, want := crex.Reason(err), "file /archives/a.tar.zst could not be removed"; got != want {
		t.Errorf("Reason = %q, want %q", got, want)
	}
}
