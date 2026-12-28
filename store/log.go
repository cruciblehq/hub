package store

import (
	"context"

	"github.com/cruciblehq/crux/crex"
)

// Returns err with what failed and what whoever runs the hub can do about it.
//
// The description says what failed, and the recovery is meant for whoever
// runs the hub. The error keeps err's identity and reason.
func storeFailure(description, recovery string, err error) error {
	return crex.From(err).
		Description(description).
		Recovery(recovery).
		Err()
}

// Logs err, a failure the store cannot return to its caller, for whoever runs
// the hub.
//
// The record holds the error that [storeFailure] builds from the description,
// the recovery, and err. attrs are key and value pairs naming what the failure
// concerns.
func logFailure(ctx context.Context, description, recovery string, err error, attrs ...any) {
	crex.LogError(ctx, storeFailure(description, recovery, err), attrs...)
}
