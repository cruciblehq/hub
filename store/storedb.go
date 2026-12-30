package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/registry"
)

// Runs SQL statements, either directly on the database or inside a transaction.
// Both [*sql.DB] and [*sql.Tx] implement it.
type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Executes an INSERT statement for namespace.
//
// Returns the created namespace with initialized timestamps on success. A
// failure wraps the database error with the namespace it could not insert.
func insertNamespace(ctx context.Context, q queryer, namespace string, info registry.NamespaceInfo) (*registry.Namespace, error) {
	now := time.Now().Unix()

	_, err := q.ExecContext(ctx, sqlNamespacesInsert,
		namespace,
		info.Description,
		now, // created_at
		now, // updated_at
	)

	if err != nil {
		return nil, crex.From(err).
			Reason("namespace %q could not be inserted into the database", namespace).
			Err()
	}

	return &registry.Namespace{
		Name:        namespace,
		Description: info.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// Queries a namespace by name from the database.
//
// Returns the namespace with its resource count on success. A failure
// wraps the database error with the namespace it could not read, and
// wraps sql.ErrNoRows if the namespace does not exist.
func getNamespace(ctx context.Context, q queryer, name string) (*registry.Namespace, error) {

	var ns registry.Namespace

	if err := q.QueryRowContext(ctx, sqlNamespacesGet, name).Scan(
		&ns.Name,
		&ns.Description,
		&ns.ResourceCount,
		&ns.CreatedAt,
		&ns.UpdatedAt,
	); err != nil {
		return nil, crex.From(err).
			Reason("namespace %q could not be read from the database", name).
			Err()
	}

	return &ns, nil
}

// Executes an UPDATE statement for a namespace's description.
//
// Returns the updated namespace on success, or sql.ErrNoRows if the namespace
// does not exist. Any other failure wraps the database error with the
// namespace it could not update.
func updateNamespace(ctx context.Context, q queryer, namespace string, update registry.NamespaceUpdate) (*registry.Namespace, error) {
	now := time.Now().Unix()

	result, err := q.ExecContext(ctx, sqlNamespacesUpdate, update.Description, now, namespace)
	if err != nil {
		return nil, crex.From(err).
			Reason("namespace %q could not be updated in the database", namespace).
			Err()
	}

	if rows, _ := result.RowsAffected(); rows == 0 {
		return nil, sql.ErrNoRows
	}

	// Return updated namespace - need to query for created_at. We could use a
	// RETURNING clause, but the cost would be to lose compatibility with some
	// databases, like MySQL.
	return getNamespace(ctx, q, namespace)
}

// Executes a DELETE statement for a namespace.
//
// A failure wraps the database error with the namespace it could not delete.
// Foreign key constraints also prevent deletion if the namespace contains
// resources, but [SQLStore.DeleteNamespace] checks for them first.
func deleteNamespace(ctx context.Context, q queryer, namespace string) error {
	if _, err := q.ExecContext(ctx, sqlNamespacesDelete, namespace); err != nil {
		return crex.From(err).
			Reason("namespace %q could not be deleted from the database", namespace).
			Err()
	}
	return nil
}

// Executes an INSERT statement for resource in namespace.
//
// Returns the created resource with initialized timestamps on success. A
// failure wraps the database error with the resource it could not insert.
func insertResource(ctx context.Context, q queryer, namespace, resource string, info registry.ResourceInfo) (*registry.Resource, error) {
	now := time.Now().Unix()

	_, err := q.ExecContext(ctx, sqlResourcesInsert, namespace, resource, info.Type, info.Description, now, now)
	if err != nil {
		return nil, crex.From(err).
			Reason("resource %s/%s could not be inserted into the database", namespace, resource).
			Err()
	}

	return &registry.Resource{
		Namespace:   namespace,
		Name:        resource,
		Type:        info.Type,
		Description: info.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// Queries a resource by namespace and name from the database.
//
// Returns the resource with its release count and the version of its highest
// public release on success. A failure wraps the database error with the
// resource it could not read, and wraps sql.ErrNoRows if the resource does not
// exist.
func getResource(ctx context.Context, q queryer, namespace, resource string) (*registry.Resource, error) {
	res, err := scanResource(q.QueryRowContext(ctx, sqlResourcesGet, namespace, resource).Scan)
	if err != nil {
		return nil, crex.From(err).
			Reason("resource %s/%s could not be read from the database", namespace, resource).
			Err()
	}
	return &res, nil
}

// Reads a resource from a row of a resource query.
//
// scan is the row's Scan method. The columns are those of sql/resources/get.sql.
// The error of scan is returned as it is, since only the caller knows which
// resource the row holds.
func scanResource(scan func(dest ...any) error) (registry.Resource, error) {
	var res registry.Resource
	var latestVersion sql.NullString
	if err := scan(&res.Namespace, &res.Name, &res.Type, &res.Description, &latestVersion, &res.ReleaseCount, &res.CreatedAt, &res.UpdatedAt); err != nil {
		return registry.Resource{}, err
	}
	if latestVersion.Valid {
		res.LatestVersion = &latestVersion.String
	}
	return res, nil
}

// Executes an UPDATE statement for a resource's description.
//
// Returns the updated resource on success, or sql.ErrNoRows if the resource
// does not exist. Any other failure wraps the database error with the resource
// it could not update.
func updateResource(ctx context.Context, q queryer, namespace, resource string, update registry.ResourceUpdate) (*registry.Resource, error) {
	now := time.Now().Unix()

	result, err := q.ExecContext(ctx, sqlResourcesUpdate, update.Description, now, namespace, resource)
	if err != nil {
		return nil, crex.From(err).
			Reason("resource %s/%s could not be updated in the database", namespace, resource).
			Err()
	}

	if rows, _ := result.RowsAffected(); rows == 0 {
		return nil, sql.ErrNoRows
	}

	// Return updated resource - need to query for created_at.  We could use a
	// RETURNING clause, but the cost would be to lose compatibility with some
	// databases, like MySQL.
	return getResource(ctx, q, namespace, resource)
}

// Executes a DELETE statement for a resource.
//
// A failure wraps the database error with the resource it could not delete.
// Foreign key constraints prevent deletion if the resource contains releases.
func deleteResource(ctx context.Context, q queryer, namespace, resource string) error {
	if _, err := q.ExecContext(ctx, sqlResourcesDelete, namespace, resource); err != nil {
		return crex.From(err).
			Reason("resource %s/%s could not be deleted from the database", namespace, resource).
			Err()
	}
	return nil
}

// Executes an INSERT statement for the new release rel with its archive at
// path.
//
// Takes the identity, digest, and size of rel. The times are now. A failure
// wraps the database error with the release it could not insert.
func insertRelease(ctx context.Context, q queryer, rel registry.Release, path string) error {
	now := time.Now().Unix()

	_, err := q.ExecContext(ctx, sqlReleasesInsert, rel.Namespace, rel.Resource, rel.Version, rel.Digest, rel.Size, path, now, now)
	if err != nil {
		return crex.From(err).
			Reason("release %s of %s/%s could not be inserted into the database", rel.Version, rel.Namespace, rel.Resource).
			Err()
	}
	return nil
}

// Queries a release by namespace, resource, and version from the database.
//
// A failure wraps the database error with the release it could not read, and
// wraps sql.ErrNoRows if the release does not exist.
func getRelease(ctx context.Context, q queryer, namespace, resource, version string) (*registry.Release, error) {
	var rel registry.Release

	err := q.QueryRowContext(ctx, sqlReleasesGet, namespace, resource, version).Scan(
		&rel.Version, &rel.Public, &rel.Digest, &rel.Size, &rel.CreatedAt, &rel.UpdatedAt,
	)
	if err != nil {
		return nil, crex.From(err).
			Reason("release %s of %s/%s could not be read from the database", version, namespace, resource).
			Err()
	}

	rel.Namespace = namespace
	rel.Resource = resource

	return &rel, nil
}

// Queries the file system path of a release's archive.
//
// A failure wraps the database error with the release whose path it could not
// read, and wraps sql.ErrNoRows if the release does not exist.
func getArchivePath(ctx context.Context, q queryer, namespace, resource, version string) (string, error) {
	var path string
	if err := q.QueryRowContext(ctx, sqlReleasesGetArchivePath, namespace, resource, version).Scan(&path); err != nil {
		return "", crex.From(err).
			Reason("the archive path of release %s of %s/%s could not be read from the database", version, namespace, resource).
			Err()
	}
	return path, nil
}

// Executes an UPDATE statement that makes a release public.
//
// Also sets the resource's latest version to this release's version when
// it is higher than the current one. Run it in a transaction so both changes
// are written together. Public releases are never deleted, so the latest
// version only ever increases. Returns sql.ErrNoRows if the release does not
// exist. Any other failure wraps the database error with what it could not
// read or write.
func makePublic(ctx context.Context, q queryer, namespace, resource, version string) error {
	now := time.Now().Unix()

	result, err := q.ExecContext(ctx, sqlReleasesMakePublic, now, namespace, resource, version)
	if err != nil {
		return crex.From(err).
			Reason("release %s of %s/%s could not be made public in the database", version, namespace, resource).
			Err()
	}

	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}

	var latest sql.NullString
	if err := q.QueryRowContext(ctx, sqlResourcesGetLatestVersion, namespace, resource).Scan(&latest); err != nil {
		return crex.From(err).
			Reason("the latest version of resource %s/%s could not be read from the database", namespace, resource).
			Err()
	}
	if !latest.Valid || isHigher(version, latest.String) {
		if _, err := q.ExecContext(ctx, sqlResourcesSetLatestVersion, version, namespace, resource); err != nil {
			return crex.From(err).
				Reason("the latest version of resource %s/%s could not be set to %s in the database", namespace, resource, version).
				Err()
		}
	}
	return nil
}

// Executes a DELETE statement for a release.
//
// A failure wraps the database error with the release it could not delete.
func deleteRelease(ctx context.Context, q queryer, namespace, resource, version string) error {
	if _, err := q.ExecContext(ctx, sqlReleasesDelete, namespace, resource, version); err != nil {
		return crex.From(err).
			Reason("release %s of %s/%s could not be deleted from the database", version, namespace, resource).
			Err()
	}
	return nil
}

// Queries a page of namespaces from the database.
//
// Returns at most limit namespaces whose names come after after, ordered by
// name. A failure wraps the database error with what it could not read.
func listNamespaces(ctx context.Context, q queryer, after string, limit int) ([]registry.Namespace, error) {
	rows, err := q.QueryContext(ctx, sqlNamespacesList, after, limit)
	if err != nil {
		return nil, crex.From(err).
			Reason("the namespaces could not be queried from the database").
			Err()
	}
	defer rows.Close()

	namespaces := []registry.Namespace{}
	for rows.Next() {
		var ns registry.Namespace
		if err := rows.Scan(&ns.Name, &ns.Description, &ns.ResourceCount, &ns.CreatedAt, &ns.UpdatedAt); err != nil {
			return nil, crex.From(err).
				Reason("a namespace could not be read from the query result").
				Err()
		}
		namespaces = append(namespaces, ns)
	}
	if err := rows.Err(); err != nil {
		return nil, crex.From(err).
			Reason("the namespaces could not be read from the database").
			Err()
	}
	return namespaces, nil
}

// Queries a page of the resources in a namespace from the database.
//
// Returns at most limit resources whose names come after after, ordered by
// name. A failure wraps the database error with what it could not read.
func listResources(ctx context.Context, q queryer, namespace, after string, limit int) ([]registry.Resource, error) {
	rows, err := q.QueryContext(ctx, sqlResourcesList, namespace, after, limit)
	if err != nil {
		return nil, crex.From(err).
			Reason("the resources of namespace %q could not be queried from the database", namespace).
			Err()
	}
	defer rows.Close()

	resources := []registry.Resource{}
	for rows.Next() {
		res, err := scanResource(rows.Scan)
		if err != nil {
			return nil, crex.From(err).
				Reason("a resource of namespace %q could not be read from the query result", namespace).
				Err()
		}
		resources = append(resources, res)
	}
	if err := rows.Err(); err != nil {
		return nil, crex.From(err).
			Reason("the resources of namespace %q could not be read from the database", namespace).
			Err()
	}
	return resources, nil
}

// Queries a page of a resource's releases from the database.
//
// Returns at most limit releases that come after the key after, ordered by
// creation time, then by version. A failure wraps the database error with what
// it could not read.
func listReleases(ctx context.Context, q queryer, namespace, resource string, after releaseKey, limit int) ([]registry.Release, error) {
	rows, err := q.QueryContext(ctx, sqlReleasesList, namespace, resource, after.CreatedAt, after.CreatedAt, after.Version, limit)
	if err != nil {
		return nil, crex.From(err).
			Reason("the releases of resource %s/%s could not be queried from the database", namespace, resource).
			Err()
	}
	defer rows.Close()

	releases := []registry.Release{}
	for rows.Next() {
		rel := registry.Release{
			Namespace: namespace,
			Resource:  resource,
		}
		if err := rows.Scan(&rel.Version, &rel.Public, &rel.Digest, &rel.Size, &rel.CreatedAt, &rel.UpdatedAt); err != nil {
			return nil, crex.From(err).
				Reason("a release of resource %s/%s could not be read from the query result", namespace, resource).
				Err()
		}
		releases = append(releases, rel)
	}
	if err := rows.Err(); err != nil {
		return nil, crex.From(err).
			Reason("the releases of resource %s/%s could not be read from the database", namespace, resource).
			Err()
	}
	return releases, nil
}

// Queries the versions of a resource's public releases from the database.
//
// A failure wraps the database error with what it could not read.
func listPublicVersions(ctx context.Context, q queryer, namespace, resource string) ([]string, error) {
	rows, err := q.QueryContext(ctx, sqlReleasesListPublic, namespace, resource)
	if err != nil {
		return nil, crex.From(err).
			Reason("the public versions of resource %s/%s could not be queried from the database", namespace, resource).
			Err()
	}
	defer rows.Close()

	var versions []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, crex.From(err).
				Reason("a public version of resource %s/%s could not be read from the query result", namespace, resource).
				Err()
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, crex.From(err).
			Reason("the public versions of resource %s/%s could not be read from the database", namespace, resource).
			Err()
	}
	return versions, nil
}

// Returns all archive paths currently referenced by releases.
//
// The returned map is used for orphan archive garbage collection. A failure
// wraps the database error with what it could not read.
func listArchivePaths(ctx context.Context, q queryer) (map[string]struct{}, error) {
	rows, err := q.QueryContext(ctx, "SELECT path FROM releases WHERE path IS NOT NULL AND path != ''")
	if err != nil {
		return nil, crex.From(err).
			Reason("the archive paths of the releases could not be queried from the database").
			Err()
	}
	defer rows.Close()

	paths := make(map[string]struct{})
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, crex.From(err).
				Reason("an archive path could not be read from the query result").
				Err()
		}
		paths[path] = struct{}{}
	}

	if err := rows.Err(); err != nil {
		return nil, crex.From(err).
			Reason("the archive paths of the releases could not be read from the database").
			Err()
	}

	return paths, nil
}
