package server

import "github.com/cruciblehq/crux/crex"

var (
	ErrMissingRegistry     = crex.New("a registry is required")
	ErrInvalidArchiveLimit = crex.New("archive size limit is not valid")
)
