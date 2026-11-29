-- Retrieves resource metadata with its release count and the version of its
-- highest public release.
SELECT 
    namespace,
    name,
    type,
    description,
    latest_version,
    (SELECT COUNT(*) FROM releases WHERE releases.namespace = resources.namespace AND releases.resource = resources.name) AS release_count,
    created_at,
    updated_at
FROM resources
WHERE namespace = ? AND name = ?;
