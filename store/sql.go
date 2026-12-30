package store

// The embed package fills the SQL variables below at compile time.
import _ "embed"

// Schema definition for creating all registry tables.
//
// All foreign key constraints use ON DELETE RESTRICT to prevent accidental
// data loss. Deletion must be done bottom-up (releases first, then resources,
// then namespaces).
//
// Archive data is stored within the releases table (digest, size, path). A
// release row is inserted with its archive by CreateRelease.
//
//go:embed sql/schema.sql
var sqlSchema string

// Statements on namespaces.
var (
	//go:embed sql/namespaces/insert.sql
	sqlNamespacesInsert string // Insert new namespace
	//go:embed sql/namespaces/get.sql
	sqlNamespacesGet string // Get namespace details
	//go:embed sql/namespaces/list.sql
	sqlNamespacesList string // List all namespaces
	//go:embed sql/namespaces/update.sql
	sqlNamespacesUpdate string // Update namespace description
	//go:embed sql/namespaces/delete.sql
	sqlNamespacesDelete string // Delete namespace (requires no resources)
)

// Statements on resources.
var (
	//go:embed sql/resources/insert.sql
	sqlResourcesInsert string // Insert new resource
	//go:embed sql/resources/get.sql
	sqlResourcesGet string // Get resource details
	//go:embed sql/resources/get_latest_version.sql
	sqlResourcesGetLatestVersion string // Get version of highest public release
	//go:embed sql/resources/set_latest_version.sql
	sqlResourcesSetLatestVersion string // Set version of highest public release
	//go:embed sql/resources/list.sql
	sqlResourcesList string // List resources in namespace
	//go:embed sql/resources/update.sql
	sqlResourcesUpdate string // Update resource description
	//go:embed sql/resources/delete.sql
	sqlResourcesDelete string // Delete resource (requires no releases)
)

// Statements on releases.
var (
	//go:embed sql/releases/insert.sql
	sqlReleasesInsert string // Insert new release with its archive
	//go:embed sql/releases/get.sql
	sqlReleasesGet string // Get release with archive size and digest
	//go:embed sql/releases/get_archive_path.sql
	sqlReleasesGetArchivePath string // Get archive file path
	//go:embed sql/releases/list.sql
	sqlReleasesList string // List a page of releases for resource
	//go:embed sql/releases/list_public.sql
	sqlReleasesListPublic string // List versions of public releases for resource
	//go:embed sql/releases/make_public.sql
	sqlReleasesMakePublic string // Make release public
	//go:embed sql/releases/delete.sql
	sqlReleasesDelete string // Delete release
)
