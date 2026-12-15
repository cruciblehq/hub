// Package main serves the Crucible registry.
//
// hub opens its SQLite database and its archive directory, and serves the
// registry API over HTTP until SIGINT or SIGTERM. The environment sets the
// database path (DB_PATH), the archive directory (ARCHIVE_ROOT), the port
// (PORT), and the most bytes a release archive may have (MAX_ARCHIVE_SIZE).
package main
