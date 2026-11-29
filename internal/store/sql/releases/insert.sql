-- Creates a new release with its archive.
--
-- A release never exists without its archive, so digest, size, and path are
-- set when the release is created.
INSERT INTO releases (namespace, resource, version, digest, size, path, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);
