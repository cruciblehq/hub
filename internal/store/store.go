// Package store implements the [registry.Registry] interface using SQL databases.
//
// Provides persistent storage of namespaces, resources, releases, and
// archives. Supports any SQL database with a compatible driver (SQLite,
// PostgreSQL, MySQL, etc.). Uses SQL transactions for changes whose checks
// must hold until they are written, and foreign keys for referential
// integrity. Safe for concurrent use.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
)

const (
	errMsgCreateNamespace       = "unable to create namespace due to internal error"
	errMsgRetrieveNamespace     = "unable to retrieve namespace information"
	errMsgSaveNamespaceChanges  = "unable to save namespace changes"
	errMsgRemoveNamespace       = "unable to remove namespace"
	errMsgRetrieveNamespaceList = "unable to retrieve namespace list"
	errMsgNamespaceNotFound     = "namespace not found"
	errMsgNamespaceExists       = "namespace already exists"
	errMsgNamespaceNotEmpty     = "namespace has resources and cannot be removed"

	errMsgCreateResource       = "unable to create resource due to internal error"
	errMsgRetrieveResource     = "unable to retrieve resource information"
	errMsgSaveResourceChanges  = "unable to save resource changes"
	errMsgRemoveResource       = "unable to remove resource"
	errMsgRetrieveResourceList = "unable to retrieve resource list for namespace"
	errMsgResourceNotFound     = "resource not found"
	errMsgResourceExists       = "resource already exists"
	errMsgResourceNotEmpty     = "resource has releases and cannot be removed"

	errMsgRetrieveRelease     = "unable to retrieve release information"
	errMsgSaveReleaseChanges  = "unable to save release changes"
	errMsgRemoveRelease       = "unable to remove release"
	errMsgRetrieveReleaseList = "unable to retrieve release list for resource"
	errMsgReleaseNotFound     = "release not found"
	errMsgReleaseExists       = "the resource already has a release with this version"
	errMsgReleasePublic       = "release is public and cannot change"
	errMsgReleaseSuperseded   = "the public release with version %q has the same major and minor and a higher version"
	errMsgPublicPrerelease    = "a release with a prerelease version cannot be made public"

	errMsgStoreArchive      = "unable to store archive"
	errMsgAccessArchiveFile = "unable to access archive file - file may be missing or inaccessible"

	errMsgPackageNoManifest       = "package has no manifest %q at its root"
	errMsgPackageManifestTooLarge = "package manifest %q is larger than %d bytes"
	errMsgPackageNotArchive       = "package is not a tar archive compressed with Zstandard"
	errMsgPackageManifestInvalid  = "package manifest is not valid: %v"
	errMsgPackageName             = "package names resource %q where %q is expected"
	errMsgPackageType             = "package has resource type %q where %q is expected"
	errMsgPackageVersion          = "package has version %q where %q is expected"
	errMsgPackageNotPortable      = "package blueprint cannot be used on other machines: %v"

	errMsgInvalidCursor = "page cursor was not issued by this registry"
)

// Implements the [registry.Registry] interface using SQL databases.
//
// Provides persistent storage of namespaces, resources, releases, and
// archives. Supports any SQL database with a compatible driver (SQLite,
// PostgreSQL, MySQL, etc.). The store holds no lock. Each change whose checks
// must hold until it is written runs in one database transaction, and the
// database keeps concurrent transactions apart. On SQLite, writes are
// serialized by the database. The store does not own the database connection.
// The caller is responsible for connection lifecycle management, including
// calling Close() on the *sql.DB.
type SQLStore struct {
	db          *sql.DB      // Database connection.
	logger      *slog.Logger // Logger for store operations.
	archiveRoot string       // Root directory for archive storage.
}

// Creates a new SQL database-backed registry store.
//
// The caller is responsible for:
//   - Opening the database connection with appropriate driver and settings
//   - Enabling driver-specific features (e.g., PRAGMA foreign_keys for SQLite)
//   - On SQLite, setting a busy timeout and starting transactions with
//     BEGIN IMMEDIATE, so concurrent writes wait for each other instead of
//     failing
//   - Managing connection lifecycle (calling Close() when done)
//   - Providing the archiveRoot directory where archive files will be stored
//
// The store will create the necessary schema if it doesn't exist.
func New(ctx context.Context, db *sql.DB, archiveRoot string, logger *slog.Logger) (*SQLStore, error) {
	if logger == nil {
		logger = slog.Default()
	}

	if _, err := db.ExecContext(ctx, sqlSchema); err != nil {
		logger.Error("failed to create schema", "error", err)
		return nil, &registry.Error{
			Code:    registry.ErrorCodeInternalError,
			Message: "failed to create schema",
		}
	}

	s := &SQLStore{
		db:          db,
		logger:      logger,
		archiveRoot: archiveRoot,
	}

	if err := s.cleanupOrphanArchiveFiles(ctx); err != nil {
		logger.Warn("failed to clean orphan archive files", "error", err)
	}

	return s, nil
}

// Creates namespace in the registry.
func (s *SQLStore) CreateNamespace(ctx context.Context, namespace string, info registry.NamespaceInfo) (ns *registry.Namespace, err error) {
	if err := checkNamespace(namespace); err != nil {
		return nil, err
	}

	if ns, err = insertNamespace(ctx, s.db, namespace, info); err != nil {
		if _, err := getNamespace(ctx, s.db, namespace); err == nil {
			return nil, &registry.Error{
				Code:    registry.ErrorCodeNamespaceExists,
				Message: errMsgNamespaceExists,
			}
		}

		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgCreateNamespace, err, "namespace", namespace)
	}

	return ns, nil
}

// Retrieves a namespace with its resource count.
func (s *SQLStore) ReadNamespace(ctx context.Context, namespace string) (*registry.Namespace, error) {
	if err := checkNamespace(namespace); err != nil {
		return nil, err
	}

	ns, err := getNamespace(ctx, s.db, namespace)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgNamespaceNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveNamespace, err, "namespace", namespace)
	}

	return ns, nil
}

// Changes the description of a namespace.
func (s *SQLStore) UpdateNamespace(ctx context.Context, namespace string, update registry.NamespaceUpdate) (*registry.Namespace, error) {
	if err := checkNamespace(namespace); err != nil {
		return nil, err
	}

	ns, err := updateNamespace(ctx, s.db, namespace, update)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgNamespaceNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgSaveNamespaceChanges, err, "namespace", namespace)
	}

	return ns, nil
}

// Permanently removes a namespace.
//
// The check for resources and the removal run in one transaction, so a
// resource created at the same time cannot be left without its namespace. A
// namespace that has resources fails with
// [registry.ErrorCodeNamespaceNotEmpty], and a missing namespace with
// [registry.ErrorCodeNotFound].
func (s *SQLStore) RemoveNamespace(ctx context.Context, namespace string) error {
	if err := checkNamespace(namespace); err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRemoveNamespace, err, "namespace", namespace)
	}
	defer tx.Rollback()

	ns, err := getNamespace(ctx, tx, namespace)
	if err == sql.ErrNoRows {
		return &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgNamespaceNotFound}
	}
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveNamespace, err, "namespace", namespace)
	}
	if ns.ResourceCount > 0 {
		return &registry.Error{Code: registry.ErrorCodeNamespaceNotEmpty, Message: errMsgNamespaceNotEmpty}
	}

	if err := removeNamespace(ctx, tx, namespace); err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRemoveNamespace, err, "namespace", namespace)
	}
	if err := tx.Commit(); err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRemoveNamespace, err, "namespace", namespace)
	}

	return nil
}

// Returns one page of namespaces, ordered by name.
//
// The cursor of the next page encodes the name of the last namespace in this
// page.
func (s *SQLStore) ListNamespaces(ctx context.Context, page registry.Page) (*registry.NamespaceList, error) {
	if err := checkPage(page); err != nil {
		return nil, err
	}
	after, err := decodeNameCursor(page.Cursor, reference.ValidateNamespace)
	if err != nil {
		return nil, err
	}

	limit := pageLimit(page)
	namespaces, err := listNamespaces(ctx, s.db, after, limit+1)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveNamespaceList, err)
	}

	list := &registry.NamespaceList{Namespaces: namespaces}
	if len(namespaces) > limit {
		list.Namespaces = namespaces[:limit]
		list.NextCursor = encodeNameCursor(namespaces[limit-1].Name)
	}
	return list, nil
}

// Creates resource in namespace.
//
// The foreign key on the namespace refuses the insert when the namespace does
// not exist, even when it is removed at the same time. A resource that exists
// fails with [registry.ErrorCodeResourceExists], and a missing namespace with
// [registry.ErrorCodeNotFound].
func (s *SQLStore) CreateResource(ctx context.Context, namespace, resource string, info registry.ResourceInfo) (*registry.Resource, error) {
	if err := checkResource(namespace, resource); err != nil {
		return nil, err
	}
	if err := reference.ValidateType(info.Type); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	res, err := insertResource(ctx, s.db, namespace, resource, info)
	if err != nil {
		if _, err := getResource(ctx, s.db, namespace, resource); err == nil {
			return nil, &registry.Error{Code: registry.ErrorCodeResourceExists, Message: errMsgResourceExists}
		}

		if _, err := getNamespace(ctx, s.db, namespace); err == sql.ErrNoRows {
			return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgNamespaceNotFound}
		}

		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgCreateResource, err, "namespace", namespace, "resource", resource)
	}

	return res, nil
}

// Retrieves a resource with its release count and the version of its highest
// public release.
func (s *SQLStore) ReadResource(ctx context.Context, namespace, resource string) (*registry.Resource, error) {
	if err := checkResource(namespace, resource); err != nil {
		return nil, err
	}

	res, err := getResource(ctx, s.db, namespace, resource)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgResourceNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveResource, err, "namespace", namespace)
	}

	return res, nil
}

// Changes the description of a resource.
func (s *SQLStore) UpdateResource(ctx context.Context, namespace, resource string, update registry.ResourceUpdate) (*registry.Resource, error) {
	if err := checkResource(namespace, resource); err != nil {
		return nil, err
	}

	res, err := updateResource(ctx, s.db, namespace, resource, update)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgResourceNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgSaveResourceChanges, err, "namespace", namespace, "resource", resource)
	}

	return res, nil
}

// Permanently removes a resource.
//
// The check for releases and the removal run in one transaction. A resource
// that has releases fails with [registry.ErrorCodeResourceNotEmpty], and a
// missing namespace or resource with [registry.ErrorCodeNotFound].
func (s *SQLStore) RemoveResource(ctx context.Context, namespace, resource string) error {
	if err := checkResource(namespace, resource); err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRemoveResource, err, "namespace", namespace, "resource", resource)
	}
	defer tx.Rollback()

	res, err := getResource(ctx, tx, namespace, resource)
	if err == sql.ErrNoRows {
		return &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgResourceNotFound}
	}
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveResource, err, "namespace", namespace, "resource", resource)
	}
	if res.ReleaseCount > 0 {
		return &registry.Error{Code: registry.ErrorCodeResourceNotEmpty, Message: errMsgResourceNotEmpty}
	}

	if err := removeResource(ctx, tx, namespace, resource); err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRemoveResource, err, "namespace", namespace, "resource", resource)
	}
	if err := tx.Commit(); err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRemoveResource, err, "namespace", namespace, "resource", resource)
	}

	return nil
}

// Returns one page of the resources in a namespace, ordered by name.
//
// The cursor of the next page encodes the name of the last resource in this
// page. A missing namespace fails with [registry.ErrorCodeNotFound].
func (s *SQLStore) ListResources(ctx context.Context, namespace string, page registry.Page) (*registry.ResourceList, error) {
	if err := checkNamespace(namespace); err != nil {
		return nil, err
	}
	if err := checkPage(page); err != nil {
		return nil, err
	}
	after, err := decodeNameCursor(page.Cursor, reference.ValidateName)
	if err != nil {
		return nil, err
	}

	if err := s.checkNamespaceExists(ctx, namespace); err != nil {
		return nil, err
	}

	limit := pageLimit(page)
	resources, err := listResources(ctx, s.db, namespace, after, limit+1)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveResourceList, err, "namespace", namespace)
	}

	list := &registry.ResourceList{Resources: resources}
	if len(resources) > limit {
		list.Resources = resources[:limit]
		list.NextCursor = encodeNameCursor(resources[limit-1].Name)
	}
	return list, nil
}

// Retrieves a release with its archive details.
//
// version may be any form [reference.ParseVersion] accepts. The release is
// found by the canonical form.
func (s *SQLStore) ReadRelease(ctx context.Context, namespace, resource, version string) (*registry.Release, error) {
	version, err := checkRelease(namespace, resource, version)
	if err != nil {
		return nil, err
	}

	rel, err := getRelease(ctx, s.db, namespace, resource, version)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgReleaseNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}
	return rel, nil
}

// Makes a private release public.
//
// The checks and the change run in one transaction, which also updates the
// latest version of the resource. An already public release fails with
// [registry.ErrorCodeReleasePublic]. The release must pass
// [SQLStore.checkCanBePublic].
func (s *SQLStore) MakeReleasePublic(ctx context.Context, namespace, resource, version string) (*registry.Release, error) {
	version, err := checkRelease(namespace, resource, version)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgSaveReleaseChanges, err, "namespace", namespace, "resource", resource, "version", version)
	}
	defer tx.Rollback()

	current, err := getRelease(ctx, tx, namespace, resource, version)
	if err != nil {
		return nil, s.releaseError(err, errMsgRetrieveRelease, namespace, resource, version)
	}
	if current.Public {
		return nil, &registry.Error{Code: registry.ErrorCodeReleasePublic, Message: errMsgReleasePublic}
	}
	if err := s.checkCanBePublic(ctx, tx, current); err != nil {
		return nil, err
	}

	if err := makePublic(ctx, tx, namespace, resource, version); err != nil {
		return nil, s.releaseError(err, errMsgSaveReleaseChanges, namespace, resource, version)
	}
	rel, err := getRelease(ctx, tx, namespace, resource, version)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}
	if err := tx.Commit(); err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgSaveReleaseChanges, err, "namespace", namespace, "resource", resource, "version", version)
	}
	return rel, nil
}

// Checks that a private release can be made public.
//
// The version of the release must not be a prerelease, and must pass
// [SQLStore.checkReleaseLine] on q.
func (s *SQLStore) checkCanBePublic(ctx context.Context, q queryer, rel *registry.Release) error {
	parsed, err := reference.ParseVersion(rel.Version)
	if err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if parsed.IsPrerelease() {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: errMsgPublicPrerelease}
	}
	return s.checkReleaseLine(ctx, q, rel.Namespace, rel.Resource, rel.Version)
}

// Checks that a release with version does not go back on its release line.
//
// Reads the public releases through q. Fails with
// [registry.ErrorCodeReleaseSuperseded] if a public release with the same
// major and minor has a higher version. Private releases do not count.
func (s *SQLStore) checkReleaseLine(ctx context.Context, q queryer, namespace, resource, version string) error {
	candidate, err := reference.ParseVersion(version)
	if err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	public, err := listPublicVersions(ctx, q, namespace, resource)
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveReleaseList, err, "namespace", namespace, "resource", resource)
	}

	for _, other := range public {
		if isHigherOnLine(other, candidate) {
			return &registry.Error{Code: registry.ErrorCodeReleaseSuperseded, Message: fmt.Sprintf(errMsgReleaseSuperseded, other)}
		}
	}
	return nil
}

// Permanently removes a release.
//
// The check and the removal run in one transaction. The archive file is
// removed after the commit. A public release fails with
// [registry.ErrorCodeReleasePublic], and a missing namespace, resource, or
// release with [registry.ErrorCodeNotFound].
func (s *SQLStore) RemoveRelease(ctx context.Context, namespace, resource, version string) error {
	version, err := checkRelease(namespace, resource, version)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRemoveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}
	defer tx.Rollback()

	rel, err := getRelease(ctx, tx, namespace, resource, version)
	if err != nil {
		return s.releaseError(err, errMsgRetrieveRelease, namespace, resource, version)
	}
	if rel.Public {
		return &registry.Error{Code: registry.ErrorCodeReleasePublic, Message: errMsgReleasePublic}
	}

	path, err := getArchivePath(ctx, tx, namespace, resource, version)
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}

	if err := removeRelease(ctx, tx, namespace, resource, version); err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRemoveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}
	if err := tx.Commit(); err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRemoveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}

	if err := s.removeArchiveFileAndParents(path); err != nil {
		s.logger.Warn("failed to remove archive file after release removal", "namespace", namespace, "resource", resource, "version", version, "path", path, "error", err)
	}
	return nil
}

// Returns one page of the releases of a resource, ordered by creation time,
// then by version.
//
// The cursor of the next page encodes the creation time and version of the
// last release in this page. A missing namespace or resource fails with
// [registry.ErrorCodeNotFound].
func (s *SQLStore) ListReleases(ctx context.Context, namespace, resource string, page registry.Page) (*registry.ReleaseList, error) {
	if err := checkResource(namespace, resource); err != nil {
		return nil, err
	}
	if err := checkPage(page); err != nil {
		return nil, err
	}
	after, err := decodeReleaseCursor(page.Cursor)
	if err != nil {
		return nil, err
	}

	if err := s.checkResourceExists(ctx, namespace, resource); err != nil {
		return nil, err
	}

	limit := pageLimit(page)
	releases, err := listReleases(ctx, s.db, namespace, resource, after, limit+1)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveReleaseList, err, "namespace", namespace, "resource", resource)
	}

	list := &registry.ReleaseList{Releases: releases}
	if len(releases) > limit {
		list.Releases = releases[:limit]
		list.NextCursor = encodeReleaseCursor(releases[limit-1])
	}
	return list, nil
}

// Creates the release at version from info and its archive.
//
// version may be any form [reference.ParseVersion] accepts. The release is
// created under the canonical form, private, with the archive as its one
// build. The steps run in this order:
//
//  1. Check the arguments and read the resource, whose type the package must
//     have.
//  2. Write the archive to a temporary file in the archive root, with no lock
//     held, and compute its digest and size.
//  3. Check the package with [checkPackage].
//  4. In one transaction, check the release line with
//     [SQLStore.checkReleaseLine], insert the release row, move the temporary
//     file to its final path, and commit.
//
// If a step fails, the file is removed and the transaction rolled back, so a
// failed creation records nothing. If the commit fails after the move, the
// moved file is removed. A crash leaves at most an orphan file, which
// [SQLStore.cleanupOrphanArchiveFiles] removes on the next start.
//
// Fails with [registry.ErrorCodeBadRequest] if an argument or the package is
// not valid, with [registry.ErrorCodeReleaseSuperseded] if a public release
// with the same major and minor has a higher version, with
// [registry.ErrorCodeReleaseExists] if the resource has a release with this
// version, even when the archive is the same, and with
// [registry.ErrorCodeNotFound] if the resource does not exist. When reading
// archiveReader fails, the error wraps [ErrReceiveArchive] and the read error.
func (s *SQLStore) CreateRelease(ctx context.Context, namespace, resource, version string, info registry.ReleaseInfo, archiveReader io.Reader) (*registry.Release, error) {
	version, err := checkRelease(namespace, resource, version)
	if err != nil {
		return nil, err
	}
	if err := info.Validate(); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	res, err := getResource(ctx, s.db, namespace, resource)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgResourceNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveResource, err, "namespace", namespace, "resource", resource)
	}

	tmp, digest, size, err := s.receiveArchiveFile(archiveReader)
	if err != nil {
		return nil, err
	}
	defer tmp.Abort()

	if err := checkPackage(io.NewSectionReader(tmp, 0, size), namespace, resource, res.Type, version); err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgStoreArchive, err, "namespace", namespace, "resource", resource, "version", version)
	}
	defer tx.Rollback()

	if err := s.checkReleaseLine(ctx, tx, namespace, resource, version); err != nil {
		return nil, err
	}

	path := s.archiveFinalPath(namespace, resource, version, digest)
	if err := insertRelease(ctx, tx, registry.Release{Namespace: namespace, Resource: resource, Version: version, Digest: digest, Size: size}, path); err != nil {
		return nil, s.insertReleaseError(ctx, tx, err, namespace, resource, version)
	}
	rel, err := getRelease(ctx, tx, namespace, resource, version)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}

	if err := s.moveArchiveFile(tmp, path); err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgStoreArchive, err, "namespace", namespace, "resource", resource, "version", version)
	}
	if err := tx.Commit(); err != nil {
		if removeErr := s.removeArchiveFileAndParents(path); removeErr != nil {
			s.logger.Warn("failed to remove archive file after failed release creation", "namespace", namespace, "resource", resource, "version", version, "path", path, "error", removeErr)
		}
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgStoreArchive, err, "namespace", namespace, "resource", resource, "version", version)
	}

	return rel, nil
}

// Maps a failed insert of a release to a registry error.
//
// Looks through q for the cause. Fails with [registry.ErrorCodeReleaseExists]
// if the resource has a release with this version, with
// [registry.ErrorCodeNotFound] if the resource does not exist, and otherwise
// with an internal error for err.
func (s *SQLStore) insertReleaseError(ctx context.Context, q queryer, err error, namespace, resource, version string) error {
	if _, getErr := getRelease(ctx, q, namespace, resource, version); getErr == nil {
		return &registry.Error{Code: registry.ErrorCodeReleaseExists, Message: errMsgReleaseExists}
	}
	if _, getErr := getResource(ctx, q, namespace, resource); getErr == sql.ErrNoRows {
		return &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgResourceNotFound}
	}
	return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgStoreArchive, err, "namespace", namespace, "resource", resource, "version", version)
}

// Maps a failed query for a release to a registry error.
//
// A missing row is a not found error. Anything else is an internal error with
// message msg.
func (s *SQLStore) releaseError(err error, msg, namespace, resource, version string) error {
	if err == sql.ErrNoRows {
		return &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgReleaseNotFound}
	}
	return s.logAndReturnError(registry.ErrorCodeInternalError, msg, err, "namespace", namespace, "resource", resource, "version", version)
}

// Checks that a namespace exists.
//
// Fails with [registry.ErrorCodeNotFound] if it does not.
func (s *SQLStore) checkNamespaceExists(ctx context.Context, namespace string) error {
	_, err := getNamespace(ctx, s.db, namespace)
	if err == sql.ErrNoRows {
		return &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgNamespaceNotFound}
	}
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveNamespace, err, "namespace", namespace)
	}
	return nil
}

// Checks that a resource exists.
//
// Fails with [registry.ErrorCodeNotFound] if the namespace or resource does not.
func (s *SQLStore) checkResourceExists(ctx context.Context, namespace, resource string) error {
	_, err := getResource(ctx, s.db, namespace, resource)
	if err == sql.ErrNoRows {
		return &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgResourceNotFound}
	}
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveResource, err, "namespace", namespace, "resource", resource)
	}
	return nil
}

// Returns a reader for the archive of a release.
//
// version may be any form [reference.ParseVersion] accepts. The release is
// found by the canonical form.
func (s *SQLStore) DownloadArchive(ctx context.Context, namespace, resource, version string) (io.ReadCloser, error) {
	version, err := checkRelease(namespace, resource, version)
	if err != nil {
		return nil, err
	}

	path, err := getArchivePath(ctx, s.db, namespace, resource, version)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgReleaseNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgAccessArchiveFile, err, "namespace", namespace, "resource", resource, "version", version)
	}

	return file, nil
}
