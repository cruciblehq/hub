-- Retrieves a specific release with its archive size and digest.
SELECT 
    version,
    public,
    digest,
    size,
    created_at,
    updated_at
FROM releases
WHERE namespace = ? AND resource = ? AND version = ?;
