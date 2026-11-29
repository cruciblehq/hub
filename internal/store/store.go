// Package store implements the [registry.Registry] interface using SQL databases.
//
// Provides persistent storage of namespaces, resources, releases, and
// archives. Supports any SQL database with a compatible driver (SQLite,
// PostgreSQL, MySQL, etc.). Uses SQL for ACID transactions and referential
// integrity. Thread-safe for concurrent access.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry"
)

const (
	errMsgCreateNamespace       = "unable to create namespace due to internal error"
	errMsgRetrieveNamespace     = "unable to retrieve namespace information"
	errMsgSaveNamespaceChanges  = "unable to save namespace changes"
	errMsgDeleteNamespace       = "unable to delete namespace"
	errMsgRetrieveNamespaceList = "unable to retrieve namespace list"
	errMsgNamespaceNotFound     = "namespace not found"
	errMsgNamespaceExists       = "namespace already exists"
	errMsgNamespaceNotEmpty     = "namespace has resources and cannot be deleted"

	errMsgCreateResource       = "unable to create resource due to internal error"
	errMsgRetrieveResource     = "unable to retrieve resource information"
	errMsgSaveResourceChanges  = "unable to save resource changes"
	errMsgDeleteResource       = "unable to delete resource"
	errMsgRetrieveResourceList = "unable to retrieve resource list for namespace"
	errMsgResourceNotFound     = "resource not found"
	errMsgResourceExists       = "resource already exists"
	errMsgResourceNotEmpty     = "resource has releases and cannot be deleted"

	errMsgRetrieveRelease     = "unable to retrieve release information"
	errMsgSaveReleaseChanges  = "unable to save release changes"
	errMsgDeleteRelease       = "unable to delete release"
	errMsgRetrieveReleaseList = "unable to retrieve release list for resource"
	errMsgReleaseNotFound     = "release not found"
	errMsgReleaseExists       = "the resource already has a release with this version"
	errMsgReleasePublic       = "release is public and cannot change"
	errMsgReleaseSuperseded   = "the public release with version %q has the same major and minor and a higher version"
	errMsgPublicPrerelease    = "a release with a prerelease version cannot be made public"

	errMsgStoreArchive      = "unable to store archive"
	errMsgAccessArchiveFile = "unable to access archive file - file may be missing or inaccessible"

	errMsgInvalidCursor = "page cursor was not issued by this registry"
)

// Implements the [registry.Registry] interface using SQL databases.
//
// Provides persistent storage of namespaces, resources, releases,
// and archives. Supports any SQL database with a compatible driver (SQLite,
// PostgreSQL, MySQL, etc.). Uses SQL for ACID transactions and referential
// integrity. Thread-safe for concurrent access. The store does not own
// the database connection. The caller is responsible for connection lifecycle
// management, including calling Close() on the *sql.DB.
type SQLStore struct {
	db          *sql.DB      // Database connection
	logger      *slog.Logger // Logger for store operations
	archiveRoot string       // Root directory for archive storage
	mu          sync.RWMutex // Serializes changes whose checks must hold until they are written, and archive storage operations
}

// Creates a new SQL database-backed registry store.
//
// The caller is responsible for:
//   - Opening the database connection with appropriate driver and settings
//   - Enabling driver-specific features (e.g., PRAGMA foreign_keys for SQLite)
//   - Managing connection lifecycle (calling Close() when done)
//   - Providing the archiveRoot directory where archive files will be stored
//
// The store will create the necessary schema if it doesn't exist.
func New(ctx context.Context, db *sql.DB, archiveRoot string, logger *slog.Logger) (*SQLStore, error) {
	logger = defaultLogger(logger)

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
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	if ns, err = s.insertNamespace(ctx, namespace, info); err != nil {
		if _, err := s.getNamespace(ctx, namespace); err == nil {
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
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	ns, err := s.getNamespace(ctx, namespace)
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
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	ns, err := s.updateNamespace(ctx, namespace, update)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgNamespaceNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgSaveNamespaceChanges, err, "namespace", namespace)
	}

	return ns, nil
}

// Permanently deletes a namespace.
//
// Holds the store lock, so that [SQLStore.CreateResource] does not add a
// resource between the check and the delete. A namespace that has resources
// fails with [registry.ErrorCodeNamespaceNotEmpty], and a missing namespace
// with [registry.ErrorCodeNotFound].
func (s *SQLStore) DeleteNamespace(ctx context.Context, namespace string) error {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	ns, err := s.getNamespace(ctx, namespace)
	if err == sql.ErrNoRows {
		return &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgNamespaceNotFound}
	}
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveNamespace, err, "namespace", namespace)
	}
	if ns.ResourceCount > 0 {
		return &registry.Error{Code: registry.ErrorCodeNamespaceNotEmpty, Message: errMsgNamespaceNotEmpty}
	}

	if err := s.deleteNamespace(ctx, namespace); err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgDeleteNamespace, err, "namespace", namespace)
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
	namespaces, err := s.listNamespaces(ctx, after, limit+1)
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
// Holds the store lock, so that [SQLStore.DeleteNamespace] does not delete
// the namespace between its check and the insert.
func (s *SQLStore) CreateResource(ctx context.Context, namespace, resource string, info registry.ResourceInfo) (*registry.Resource, error) {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateType(info.Type); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.insertResource(ctx, namespace, resource, info)
	if err != nil {
		if _, err := s.getResource(ctx, namespace, resource); err == nil {
			return nil, &registry.Error{Code: registry.ErrorCodeResourceExists, Message: errMsgResourceExists}
		}

		if _, err := s.getNamespace(ctx, namespace); err == sql.ErrNoRows {
			return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgNamespaceNotFound}
		}

		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgCreateResource, err, "namespace", namespace, "resource", resource)
	}

	return res, nil
}

// Retrieves a resource with its release count and the version of its highest
// public release.
func (s *SQLStore) ReadResource(ctx context.Context, namespace, resource string) (*registry.Resource, error) {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	res, err := s.getResource(ctx, namespace, resource)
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
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	res, err := s.updateResource(ctx, namespace, resource, update)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgResourceNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgSaveResourceChanges, err, "namespace", namespace, "resource", resource)
	}

	return res, nil
}

// Permanently deletes a resource.
//
// A resource that has releases fails with [registry.ErrorCodeResourceNotEmpty],
// and a missing namespace or resource with [registry.ErrorCodeNotFound].
func (s *SQLStore) DeleteResource(ctx context.Context, namespace, resource string) error {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.getResource(ctx, namespace, resource)
	if err == sql.ErrNoRows {
		return &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgResourceNotFound}
	}
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveResource, err, "namespace", namespace, "resource", resource)
	}
	if res.ReleaseCount > 0 {
		return &registry.Error{Code: registry.ErrorCodeResourceNotEmpty, Message: errMsgResourceNotEmpty}
	}

	if err := s.deleteResource(ctx, namespace, resource); err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgDeleteResource, err, "namespace", namespace, "resource", resource)
	}

	return nil
}

// Returns one page of the resources in a namespace, ordered by name.
//
// The cursor of the next page encodes the name of the last resource in this
// page. A missing namespace fails with [registry.ErrorCodeNotFound].
func (s *SQLStore) ListResources(ctx context.Context, namespace string, page registry.Page) (*registry.ResourceList, error) {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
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
	resources, err := s.listResources(ctx, namespace, after, limit+1)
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
func (s *SQLStore) ReadRelease(ctx context.Context, namespace, resource, version string) (*registry.Release, error) {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if _, err := reference.ParseVersion(version); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	rel, err := s.getRelease(ctx, namespace, resource, version)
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
// An already public release fails with [registry.ErrorCodeReleasePublic]. The
// release must pass [SQLStore.checkCanBePublic].
func (s *SQLStore) MakeReleasePublic(ctx context.Context, namespace, resource, version string) (*registry.Release, error) {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if _, err := reference.ParseVersion(version); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := s.getRelease(ctx, namespace, resource, version)
	if err != nil {
		return nil, s.releaseError(err, errMsgRetrieveRelease, namespace, resource, version)
	}
	if current.Public {
		return nil, &registry.Error{Code: registry.ErrorCodeReleasePublic, Message: errMsgReleasePublic}
	}
	if err := s.checkCanBePublic(ctx, current); err != nil {
		return nil, err
	}

	rel, err := s.makePublic(ctx, namespace, resource, version)
	if err == sql.ErrNoRows {
		return nil, &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgReleaseNotFound}
	}
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgSaveReleaseChanges, err, "namespace", namespace, "resource", resource, "version", version)
	}
	return rel, nil
}

// Checks that a private release can be made public.
//
// The version of the release must not be a prerelease, and must pass
// [SQLStore.checkReleaseLine].
func (s *SQLStore) checkCanBePublic(ctx context.Context, rel *registry.Release) error {
	parsed, err := reference.ParseVersion(rel.Version)
	if err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if parsed.IsPrerelease() {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: errMsgPublicPrerelease}
	}
	return s.checkReleaseLine(ctx, rel.Namespace, rel.Resource, rel.Version)
}

// Checks that a release with version does not go back on its release line.
//
// Fails with [registry.ErrorCodeReleaseSuperseded] if a public release with the
// same major and minor has a higher version. Private releases do not count.
func (s *SQLStore) checkReleaseLine(ctx context.Context, namespace, resource, version string) error {
	candidate, err := reference.ParseVersion(version)
	if err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	public, err := s.listPublicVersions(ctx, namespace, resource)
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

// Whether version has the same major and minor as candidate and is higher.
func isHigherOnLine(version string, candidate *reference.Version) bool {
	v, err := reference.ParseVersion(version)
	if err != nil || v.Major != candidate.Major || v.Minor != candidate.Minor {
		return false
	}
	c, ok := v.Compare(candidate)
	return ok && c > 0
}

// Whether version is higher than other by semantic version order.
//
// A version string that does not parse is never higher, and is always lower
// than one that does.
func isHigher(version, other string) bool {
	v, err := reference.ParseVersion(version)
	if err != nil {
		return false
	}
	o, err := reference.ParseVersion(other)
	if err != nil {
		return true
	}
	c, ok := v.Compare(o)
	return ok && c > 0
}

// Permanently deletes a release.
//
// A public release fails with [registry.ErrorCodeReleasePublic], and a missing
// namespace, resource, or release with [registry.ErrorCodeNotFound].
func (s *SQLStore) DeleteRelease(ctx context.Context, namespace, resource, version string) error {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if _, err := reference.ParseVersion(version); err != nil {
		return &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rel, err := s.getRelease(ctx, namespace, resource, version)
	if err != nil {
		return s.releaseError(err, errMsgRetrieveRelease, namespace, resource, version)
	}
	if rel.Public {
		return &registry.Error{Code: registry.ErrorCodeReleasePublic, Message: errMsgReleasePublic}
	}

	path, err := s.getArchivePath(ctx, namespace, resource, version)
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}

	if err := s.deleteRelease(ctx, namespace, resource, version); err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgDeleteRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}

	if err := s.removeArchiveFileAndParents(path); err != nil {
		s.logger.Warn("failed to remove archive file after release deletion", "namespace", namespace, "resource", resource, "version", version, "path", path, "error", err)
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
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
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
	releases, err := s.listReleases(ctx, namespace, resource, after, limit+1)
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
// The release is created private, with the archive as its one build. Fails
// with [registry.ErrorCodeBadRequest] if info is not valid, with
// [registry.ErrorCodeReleaseSuperseded] if a public release with the
// same major and minor has a higher version, with
// [registry.ErrorCodeReleaseExists] if the resource has a release with this
// version, even when the archive is the same, and with
// [registry.ErrorCodeNotFound] if the resource does not exist. The archive
// file is stored before the release row is inserted. If the insert fails,
// the file is removed, so a failed creation records nothing. A crash between
// the two leaves only an orphan file, which [SQLStore.cleanupOrphanArchiveFiles]
// removes on the next start.
func (s *SQLStore) CreateRelease(ctx context.Context, namespace, resource, version string, info registry.ReleaseInfo, archiveReader io.Reader) (*registry.Release, error) {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if _, err := reference.ParseVersion(version); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := info.Validate(); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.checkReleaseLine(ctx, namespace, resource, version); err != nil {
		return nil, err
	}
	if err := s.checkReleaseCanBeCreated(ctx, namespace, resource, version); err != nil {
		return nil, err
	}

	digest, archivePath, size, err := s.storeArchiveFile(namespace, resource, version, archiveReader)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgStoreArchive, err, "namespace", namespace, "resource", resource, "version", version)
	}

	if err := s.insertRelease(ctx, namespace, resource, version, digest, archivePath, size); err != nil {
		if removeErr := s.removeArchiveFileAndParents(archivePath); removeErr != nil {
			s.logger.Warn("failed to remove archive file after failed release creation", "namespace", namespace, "resource", resource, "version", version, "path", archivePath, "error", removeErr)
		}
		if checkErr := s.checkReleaseCanBeCreated(ctx, namespace, resource, version); checkErr != nil {
			return nil, checkErr
		}
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgStoreArchive, err, "namespace", namespace, "resource", resource, "version", version)
	}

	rel, err := s.getRelease(ctx, namespace, resource, version)
	if err != nil {
		return nil, s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}

	return rel, nil
}

// Checks that a release with version can be created for the resource.
//
// Fails with [registry.ErrorCodeReleaseExists] if the resource has a release
// with this version, and with [registry.ErrorCodeNotFound] if the resource
// does not exist.
func (s *SQLStore) checkReleaseCanBeCreated(ctx context.Context, namespace, resource, version string) error {
	_, err := s.getRelease(ctx, namespace, resource, version)
	if err == nil {
		return &registry.Error{Code: registry.ErrorCodeReleaseExists, Message: errMsgReleaseExists}
	}
	if err != sql.ErrNoRows {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveRelease, err, "namespace", namespace, "resource", resource, "version", version)
	}

	return s.checkResourceExists(ctx, namespace, resource)
}

// Maps a failed query for a release to a registry error.
//
// A missing row is a not found error. Anything else is an internal error with
// message msg.
func (s *SQLStore) releaseError(err error, msg, namespace, resource, version string) error {
	if err == sql.ErrNoRows {
		return s.logAndReturnError(registry.ErrorCodeNotFound, errMsgReleaseNotFound, err, "namespace", namespace, "resource", resource, "version", version)
	}
	return s.logAndReturnError(registry.ErrorCodeInternalError, msg, err, "namespace", namespace, "resource", resource, "version", version)
}

// Checks that a namespace exists.
//
// Fails with [registry.ErrorCodeNotFound] if it does not.
func (s *SQLStore) checkNamespaceExists(ctx context.Context, namespace string) error {
	_, err := s.getNamespace(ctx, namespace)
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
	_, err := s.getResource(ctx, namespace, resource)
	if err == sql.ErrNoRows {
		return &registry.Error{Code: registry.ErrorCodeNotFound, Message: errMsgResourceNotFound}
	}
	if err != nil {
		return s.logAndReturnError(registry.ErrorCodeInternalError, errMsgRetrieveResource, err, "namespace", namespace, "resource", resource)
	}
	return nil
}

// Returns a reader for the archive of a release.
func (s *SQLStore) DownloadArchive(ctx context.Context, namespace, resource, version string) (io.ReadCloser, error) {
	if err := reference.ValidateNamespace(namespace); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if err := reference.ValidateName(resource); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}
	if _, err := reference.ParseVersion(version); err != nil {
		return nil, &registry.Error{Code: registry.ErrorCodeBadRequest, Message: err.Error()}
	}

	path, err := s.getArchivePath(ctx, namespace, resource, version)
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
