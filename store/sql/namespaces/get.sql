-- Retrieves a single namespace with its resource count.
SELECT 
    name,
    description,
    (SELECT COUNT(*) FROM resources WHERE resources.namespace = namespaces.name) AS resource_count,
    created_at,
    updated_at
FROM namespaces
WHERE name = ?;
