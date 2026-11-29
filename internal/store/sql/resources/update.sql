-- Updates an existing resource's description.
UPDATE resources
SET description = ?, updated_at = ?
WHERE namespace = ? AND name = ?;
