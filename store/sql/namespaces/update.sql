-- Updates an existing namespace's description.
UPDATE namespaces
SET description = ?, updated_at = ?
WHERE name = ?;
