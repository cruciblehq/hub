// Package server serves the registry API over HTTP.
//
// [Handler] routes each request of the registry API to the matching method
// of a [registry.Registry], and answers with its result or with its failure's
// error code. The hub's failures reach the client only as an internal error,
// and go to the default logger.
package server
