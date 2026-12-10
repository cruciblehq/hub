-- Retrieves the file system path of a release's archive.
SELECT path
FROM releases
WHERE namespace = ? AND resource = ? AND version = ?;
