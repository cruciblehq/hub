package store

import "embed"

//go:embed sql/*.sql sql/**/*.sql
var sqlFS embed.FS

// Reads a SQL file from the embedded filesystem, panicking if it doesn't exist.
func mustReadSQL(path string) string {
	data, err := sqlFS.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// Schema definition for creating all registry tables.
//
// All foreign key constraints use ON DELETE RESTRICT to prevent accidental
// data loss. Deletion must be done bottom-up (releases first, then resources,
// then namespaces).
//
// Archive data is stored within the releases table (digest, size, path). A
// release row is inserted with its archive by CreateRelease.
var sqlSchema = mustReadSQL("sql/schema.sql")

var (
	sqlNamespacesInsert = mustReadSQL("sql/namespaces/insert.sql") // Insert new namespace
	sqlNamespacesGet    = mustReadSQL("sql/namespaces/get.sql")    // Get namespace details
	sqlNamespacesList   = mustReadSQL("sql/namespaces/list.sql")   // List all namespaces
	sqlNamespacesUpdate = mustReadSQL("sql/namespaces/update.sql") // Update namespace description
	sqlNamespacesDelete = mustReadSQL("sql/namespaces/delete.sql") // Delete namespace (requires no resources)
)

var (
	sqlResourcesInsert           = mustReadSQL("sql/resources/insert.sql")             // Insert new resource
	sqlResourcesGet              = mustReadSQL("sql/resources/get.sql")                // Get resource details
	sqlResourcesGetLatestVersion = mustReadSQL("sql/resources/get_latest_version.sql") // Get version of highest public release
	sqlResourcesSetLatestVersion = mustReadSQL("sql/resources/set_latest_version.sql") // Set version of highest public release
	sqlResourcesList             = mustReadSQL("sql/resources/list.sql")               // List resources in namespace
	sqlResourcesUpdate           = mustReadSQL("sql/resources/update.sql")             // Update resource description
	sqlResourcesDelete           = mustReadSQL("sql/resources/delete.sql")             // Delete resource (requires no releases)
)

var (
	sqlReleasesInsert         = mustReadSQL("sql/releases/insert.sql")           // Insert new release with its archive
	sqlReleasesGet            = mustReadSQL("sql/releases/get.sql")              // Get release with archive size and digest
	sqlReleasesGetArchivePath = mustReadSQL("sql/releases/get_archive_path.sql") // Get archive file path
	sqlReleasesList           = mustReadSQL("sql/releases/list.sql")             // List a page of releases for resource
	sqlReleasesListPublic     = mustReadSQL("sql/releases/list_public.sql")      // List versions of public releases for resource
	sqlReleasesMakePublic     = mustReadSQL("sql/releases/make_public.sql")      // Make release public
	sqlReleasesDelete         = mustReadSQL("sql/releases/delete.sql")           // Delete release
)
