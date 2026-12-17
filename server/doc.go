// Package server serves the registry API over HTTP.
//
// [Handler] routes each request of the registry API to the matching method
// of a [registry.Registry], and answers with its result or with its failure's
// error code. A failure of the hub reaches the client only as an
// internal error, and goes to the handler's logger.
package server
