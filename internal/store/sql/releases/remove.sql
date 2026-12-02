-- Removes a release and its archive metadata.
DELETE FROM releases
WHERE namespace = ? AND resource = ? AND version = ?;
