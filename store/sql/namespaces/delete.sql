-- Removes a namespace.
--
-- Fails with foreign key constraint violation if the namespace contains any
-- resources. Resources must be removed first.
DELETE FROM namespaces
WHERE name = ?;
