# Crucible Hub

Registry server for managing and distributing Crucible resources with version
control.

## Development

### Building the Docker Image

```bash
# Build multi-platform OCI image
./scripts/build.sh
```

The build script creates a universal Docker image supporting both `linux/amd64`
and `linux/arm64`, outputting to `dist/image.tar` in OCI format.

### Environment Variables

- `PORT` - HTTP server port (default: `8080`)
- `DB_PATH` - SQLite database path (default: `./hub.db`)
- `ARCHIVE_ROOT` - Directory for storing archives (default: `./archives`)
- `MAX_ARCHIVE_SIZE` - Most bytes the body of a release creation may have, as
  a positive whole number (default: `2147483648`, 2 GiB). Larger uploads are
  refused with status 413 and code `archive_too_large`. The hub does not start
  if the value is not valid.

## Endpoints

The paths and media types are defined in `spec/registry`.

- `GET /namespaces` lists namespaces.
- `PUT`, `GET`, `PATCH`, `DELETE /namespaces/{namespace}` create, read,
  update, and delete a namespace. A namespace with resources cannot be
  deleted.
- `GET /namespaces/{namespace}/resources` lists the resources of a namespace.
- `PUT`, `GET`, `PATCH`, `DELETE /namespaces/{namespace}/resources/{resource}`
  create, read, update, and delete a resource. A resource with releases cannot
  be deleted.
- `GET .../resources/{resource}/releases` lists the releases of a resource.
- `PUT .../releases/{version}` creates a private release. The body is
  `multipart/related`: the release info message, then the package archive.
  The archive must hold a `crucible.yaml` that names this resource, type, and
  version. The version is stored in its canonical form, so `v1.2.3+a` becomes
  `1.2.3`.
- `GET` and `DELETE .../releases/{version}` read and delete a release. A
  public release cannot be deleted.
- `PUT .../releases/{version}/public` makes a release public. This cannot be
  undone.
- `GET .../releases/{version}/archive` downloads the archive.

List endpoints return one page at a time. The `limit` query parameter sets the
most items in a page. The `cursor` query parameter takes the `next_cursor` of
the previous page, which is empty on the last page.

Errors that are not meant for clients are logged, and the client receives only
the code `internal_error` with the message `internal error`.

## License

All rights reserved.
