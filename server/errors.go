package server

import "github.com/cruciblehq/utils-go/crex"

var (
	ErrMissingRegistry     = crex.New("a registry is required")
	ErrInvalidArchiveLimit = crex.New("archive size limit is not valid")
)
