package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/cruciblehq/spec/registry"
)

// Executes an INSERT statement for namespace.
//
// Returns the created namespace with initialized timestamps on success, or the
// raw database error on failure without any translation or logging.
func (s *SQLStore) insertNamespace(ctx context.Context, namespace string, info registry.NamespaceInfo) (*registry.Namespace, error) {
	now := time.Now().Unix()

	_, err := s.db.ExecContext(ctx, sqlNamespacesInsert,
		namespace,
		info.Description,
		now, // created_at
		now, // updated_at
	)

	if err != nil {
		return nil, err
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
// Returns sql.ErrNoRows if the namespace does not exist. Returns the namespace
// with its resource count on success.
func (s *SQLStore) getNamespace(ctx context.Context, name string) (*registry.Namespace, error) {

	var ns registry.Namespace

	if err := s.db.QueryRowContext(ctx, sqlNamespacesGet, name).Scan(
		&ns.Name,
		&ns.Description,
		&ns.ResourceCount,
		&ns.CreatedAt,
		&ns.UpdatedAt,
	); err != nil {
		return nil, err
	}

	return &ns, nil
}

// Executes an UPDATE statement for a namespace's description.
//
// Returns the updated namespace on success, sql.ErrNoRows if the namespace does
// not exist, or the raw database error on failure without any translation or logging.
func (s *SQLStore) updateNamespace(ctx context.Context, namespace string, update registry.NamespaceUpdate) (*registry.Namespace, error) {
	now := time.Now().Unix()

	result, err := s.db.ExecContext(ctx, sqlNamespacesUpdate, update.Description, now, namespace)
	if err != nil {
		return nil, err
	}

	if rows, _ := result.RowsAffected(); rows == 0 {
		return nil, sql.ErrNoRows
	}

	// Return updated namespace - need to query for created_at. We could use a
	// RETURNING clause, but the cost would be to lose compatibility with some
	// databases, like MySQL.
	return s.getNamespace(ctx, namespace)
}

// Executes a DELETE statement for a namespace.
//
// Returns the raw database error on failure without any translation or logging.
// Foreign key constraints also prevent deletion if the namespace contains
// resources, but [SQLStore.DeleteNamespace] checks for them first.
func (s *SQLStore) deleteNamespace(ctx context.Context, namespace string) error {
	_, err := s.db.ExecContext(ctx, sqlNamespacesDelete, namespace)
	return err
}

// Executes an INSERT statement for resource in namespace.
//
// Returns the created resource with initialized timestamps on success, or the
// raw database error on failure without any translation or logging.
func (s *SQLStore) insertResource(ctx context.Context, namespace, resource string, info registry.ResourceInfo) (*registry.Resource, error) {
	now := time.Now().Unix()

	_, err := s.db.ExecContext(ctx, sqlResourcesInsert, namespace, resource, info.Type, info.Description, now, now)
	if err != nil {
		return nil, err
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
// Returns sql.ErrNoRows if the resource does not exist. Returns the resource
// with its release count and the version of its highest public release on
// success.
func (s *SQLStore) getResource(ctx context.Context, namespace, resource string) (*registry.Resource, error) {
	res, err := scanResource(s.db.QueryRowContext(ctx, sqlResourcesGet, namespace, resource).Scan)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Reads a resource from a row of a resource query.
//
// scan is the Scan method of the row. The columns are those of
// sql/resources/get.sql.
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
// Returns the updated resource on success, sql.ErrNoRows if the resource does
// not exist, or the raw database error on failure without any translation or logging.
func (s *SQLStore) updateResource(ctx context.Context, namespace, resource string, update registry.ResourceUpdate) (*registry.Resource, error) {
	now := time.Now().Unix()

	result, err := s.db.ExecContext(ctx, sqlResourcesUpdate, update.Description, now, namespace, resource)
	if err != nil {
		return nil, err
	}

	if rows, _ := result.RowsAffected(); rows == 0 {
		return nil, sql.ErrNoRows
	}

	// Return updated resource - need to query for created_at.  We could use a
	// RETURNING clause, but the cost would be to lose compatibility with some
	// databases, like MySQL.
	return s.getResource(ctx, namespace, resource)
}

// Executes a DELETE statement for a resource.
//
// Returns the raw database error on failure without any translation or logging.
// Foreign key constraints prevent deletion if the resource contains releases.
func (s *SQLStore) deleteResource(ctx context.Context, namespace, resource string) error {
	_, err := s.db.ExecContext(ctx, sqlResourcesDelete, namespace, resource)
	return err
}

// Executes an INSERT statement for a new release with its archive.
//
// The archive at path has the given digest and size. Returns the raw database
// error on failure without any translation or logging.
func (s *SQLStore) insertRelease(ctx context.Context, namespace, resource, version, digest, path string, size int64) error {
	now := time.Now().Unix()

	_, err := s.db.ExecContext(ctx, sqlReleasesInsert, namespace, resource, version, digest, size, path, now, now)
	return err
}

// Queries a release by namespace, resource, and version from the database.
//
// Returns sql.ErrNoRows if the release does not exist.
func (s *SQLStore) getRelease(ctx context.Context, namespace, resource, version string) (*registry.Release, error) {
	var rel registry.Release

	err := s.db.QueryRowContext(ctx, sqlReleasesGet, namespace, resource, version).Scan(
		&rel.Version, &rel.Public, &rel.Digest, &rel.Size, &rel.CreatedAt, &rel.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	rel.Namespace = namespace
	rel.Resource = resource

	return &rel, nil
}

// Queries the file system path of a release's archive.
//
// Returns sql.ErrNoRows if the release does not exist.
func (s *SQLStore) getArchivePath(ctx context.Context, namespace, resource, version string) (string, error) {
	var path string
	if err := s.db.QueryRowContext(ctx, sqlReleasesGetArchivePath, namespace, resource, version).Scan(&path); err != nil {
		return "", err
	}
	return path, nil
}

// Executes an UPDATE statement that makes a release public.
//
// In the same transaction, sets the resource's latest version to the version
// of this release when it is higher than the current one. Public releases are
// never deleted, so the latest version only ever increases. Returns the
// updated release on success, sql.ErrNoRows if the release does not exist, or
// the raw database error on failure without any translation or logging.
func (s *SQLStore) makePublic(ctx context.Context, namespace, resource, version string) (*registry.Release, error) {
	now := time.Now().Unix()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, sqlReleasesMakePublic, now, namespace, resource, version)
	if err != nil {
		return nil, err
	}

	if rows, _ := result.RowsAffected(); rows == 0 {
		return nil, sql.ErrNoRows
	}

	var latest sql.NullString
	if err := tx.QueryRowContext(ctx, sqlResourcesGetLatestVersion, namespace, resource).Scan(&latest); err != nil {
		return nil, err
	}
	if !latest.Valid || isHigher(version, latest.String) {
		if _, err := tx.ExecContext(ctx, sqlResourcesSetLatestVersion, version, namespace, resource); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	// Return updated release - need to query for created_at and archive
	// details. We could use a RETURNING clause, but the cost would be to lose
	// compatibility with some databases, like MySQL.
	return s.getRelease(ctx, namespace, resource, version)
}

// Executes a DELETE statement for a release.
//
// Returns the raw database error on failure without any translation or logging.
func (s *SQLStore) deleteRelease(ctx context.Context, namespace, resource, version string) error {
	_, err := s.db.ExecContext(ctx, sqlReleasesDelete, namespace, resource, version)
	return err
}

// Queries a page of namespaces from the database.
//
// Returns at most limit namespaces whose names come after after, ordered by
// name. Returns the raw database error on failure without any translation or
// logging.
func (s *SQLStore) listNamespaces(ctx context.Context, after string, limit int) ([]registry.Namespace, error) {
	rows, err := s.db.QueryContext(ctx, sqlNamespacesList, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	namespaces := []registry.Namespace{}
	for rows.Next() {
		var ns registry.Namespace
		if err := rows.Scan(&ns.Name, &ns.Description, &ns.ResourceCount, &ns.CreatedAt, &ns.UpdatedAt); err != nil {
			return nil, err
		}
		namespaces = append(namespaces, ns)
	}
	return namespaces, rows.Err()
}

// Queries a page of the resources in a namespace from the database.
//
// Returns at most limit resources whose names come after after, ordered by
// name. Returns the raw database error on failure without any translation or
// logging.
func (s *SQLStore) listResources(ctx context.Context, namespace, after string, limit int) ([]registry.Resource, error) {
	rows, err := s.db.QueryContext(ctx, sqlResourcesList, namespace, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	resources := []registry.Resource{}
	for rows.Next() {
		res, err := scanResource(rows.Scan)
		if err != nil {
			return nil, err
		}
		resources = append(resources, res)
	}
	return resources, rows.Err()
}

// Queries a page of the releases of a resource from the database.
//
// Returns at most limit releases that come after the key after, ordered by
// creation time, then by version. Returns the raw database error on failure
// without any translation or logging.
func (s *SQLStore) listReleases(ctx context.Context, namespace, resource string, after releaseKey, limit int) ([]registry.Release, error) {
	rows, err := s.db.QueryContext(ctx, sqlReleasesList, namespace, resource, after.CreatedAt, after.CreatedAt, after.Version, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	releases := []registry.Release{}
	for rows.Next() {
		rel := registry.Release{Namespace: namespace, Resource: resource}
		if err := rows.Scan(&rel.Version, &rel.Public, &rel.Digest, &rel.Size, &rel.CreatedAt, &rel.UpdatedAt); err != nil {
			return nil, err
		}
		releases = append(releases, rel)
	}
	return releases, rows.Err()
}

// Queries the versions of the public releases of a resource from the database.
//
// Returns the raw database error on failure without any translation or logging.
func (s *SQLStore) listPublicVersions(ctx context.Context, namespace, resource string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, sqlReleasesListPublic, namespace, resource)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

// Returns all archive paths currently referenced by releases.
//
// The returned map is used for orphan archive garbage collection.
func (s *SQLStore) listArchivePaths(ctx context.Context) (map[string]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT path FROM releases WHERE path IS NOT NULL AND path != ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	paths := make(map[string]struct{})
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		paths[path] = struct{}{}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return paths, nil
}
