-- Lists the versions of the public releases of a resource.
--
-- Serves the check that a release does not go back on its release line.
SELECT version
FROM releases
WHERE namespace = ? AND resource = ? AND public = 1;
