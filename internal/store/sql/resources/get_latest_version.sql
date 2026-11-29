-- Retrieves the version of the highest public release of a resource, or null if
-- it has none.
SELECT latest_version
FROM resources
WHERE namespace = ? AND name = ?;
