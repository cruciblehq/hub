-- Sets the version of the highest public release of a resource.
UPDATE resources
SET latest_version = ?
WHERE namespace = ? AND name = ?;
