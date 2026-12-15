// Package store implements the [registry.Registry] interface using SQL databases.
//
// Provides persistent storage of namespaces, resources, releases, and archives.
// Supports any SQL database with a compatible driver (SQLite, PostgreSQL, MySQL,
// etc.). Uses SQL transactions for changes whose checks must hold until they are
// written, and foreign keys for referential integrity. Safe for concurrent use.
package store
