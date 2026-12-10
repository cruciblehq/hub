-- Lists one page of the releases of a resource.
--
-- Releases are ordered by creation time, then by version. The page starts
-- after the given creation time and version, which are zero and empty for the
-- first page, and holds at most the given number of rows.
SELECT 
    version,
    public,
    digest,
    size,
    created_at,
    updated_at
FROM releases
WHERE namespace = ? AND resource = ?
    AND (created_at > ? OR (created_at = ? AND version > ?))
ORDER BY created_at, version
LIMIT ?;
