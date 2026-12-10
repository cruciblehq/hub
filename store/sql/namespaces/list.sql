-- Lists one page of namespaces with their resource counts.
--
-- Namespaces are ordered by name. The page starts after the given name, which
-- is empty for the first page, and holds at most the given number of rows.
SELECT 
    name,
    description,
    (SELECT COUNT(*) FROM resources WHERE resources.namespace = namespaces.name) AS resource_count,
    created_at,
    updated_at
FROM namespaces
WHERE name > ?
ORDER BY name
LIMIT ?;
