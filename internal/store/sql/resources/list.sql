-- Lists one page of the resources in a namespace.
--
-- Returns resource metadata with release counts and the version of the highest
-- public release. Resources are ordered by name. The page starts after the given
-- name, which is empty for the first page, and holds at most the given number
-- of rows.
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
WHERE namespace = ? AND name > ?
ORDER BY name
LIMIT ?;
