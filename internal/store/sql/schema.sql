CREATE TABLE IF NOT EXISTS namespaces (
    name        TEXT NOT NULL,        -- Namespace identifier.
    description TEXT NOT NULL,        -- Description.
    created_at  INTEGER NOT NULL,     -- Unix timestamp when first cached.
    updated_at  INTEGER NOT NULL,     -- Unix timestamp when last updated.
    PRIMARY KEY (name)
);

CREATE TABLE IF NOT EXISTS resources (
    namespace      TEXT NOT NULL,     -- Parent namespace.
    name           TEXT NOT NULL,     -- Resource name.
    type           TEXT NOT NULL,     -- Resource type.
    description    TEXT NOT NULL,     -- Description.
    latest_version TEXT,              -- Version of the highest public release, by semantic version order; null when the resource has no public release.
    created_at     INTEGER NOT NULL,  -- Unix timestamp when first cached.
    updated_at     INTEGER NOT NULL,  -- Unix timestamp when last updated.
    PRIMARY KEY (namespace, name),
    FOREIGN KEY (namespace) REFERENCES namespaces(name) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS releases (
    namespace    TEXT NOT NULL,              -- Parent namespace.
    resource     TEXT NOT NULL,              -- Parent resource name.
    version      TEXT NOT NULL,              -- Semantic version of the release.
    public       INTEGER NOT NULL DEFAULT 0, -- 1 once the release is public and final.
    digest       TEXT NOT NULL,              -- Archive content digest.
    size         INTEGER NOT NULL,           -- Archive size in bytes.
    path         TEXT NOT NULL,              -- Filesystem path to archive file.
    created_at   INTEGER NOT NULL,           -- Unix timestamp when first cached.
    updated_at   INTEGER NOT NULL,           -- Unix timestamp when last updated.
    PRIMARY KEY (namespace, resource, version),
    FOREIGN KEY (namespace, resource) REFERENCES resources (namespace, name) ON DELETE RESTRICT
);

-- Serves the release list, which is ordered by creation time, then by version.
CREATE INDEX IF NOT EXISTS releases_by_creation ON releases (namespace, resource, created_at, version);
