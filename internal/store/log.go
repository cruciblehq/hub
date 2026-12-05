package store

import "github.com/cruciblehq/utils-go/crex"

const (
	descRemoveArchive = "cannot remove an archive file that no release uses"
	recoveryOrphans   = "hub removes archive files that no release uses the next time it starts. If it keeps failing, check that the archive directory can be read and written."
)

// Logs err, a failure the store cannot return to its caller, for whoever runs
// the hub.
//
// The description says what failed, and the recovery is meant for whoever
// runs the hub. attrs are key and value pairs naming what the failure
// concerns.
func (s *SQLStore) logFailure(description, recovery string, err error, attrs ...any) {
	failure := crex.From(err).
		Description(description).
		Recovery(recovery).
		Err()
	crex.LogError(s.logger, failure, attrs...)
}
