-- Removes a resource.
--
-- Fails with foreign key constraint violation if the resource contains any
-- releases. Releases must be removed first.
DELETE FROM resources
WHERE namespace = ? AND name = ?;
