-- Makes an existing release public.
UPDATE releases
SET public = 1, updated_at = ?
WHERE namespace = ? AND resource = ? AND version = ?;
