# Changelog

## v0.1.0

First public release for the GoStrix runtime, embedded templates and CLI.

- Compose isolated applications with Fx and serve typed HTTP routes with Chi.
- Register ordered authorization, input validation, interceptors and exception filters.
- Use PostgreSQL units of work, idempotency receipts, scheduled jobs, leased workers, transactional outbox delivery and receiver deduplication.
- Add optional HTTP proxy and WebSocket endpoints and observe request outcomes.
- Generate independent Go applications, feature modules, internal types and request or response DTOs.
- Run the catalog and exercise a removable, receipt-backed export feature.

### Compatibility

Use Go 1.26.12 or newer. The command-line tool targets macOS and Linux on amd64 and arm64. The default application runs without PostgreSQL. Durable processing requires host-managed migrations. The initial configuration and template schemas are both version 1.

### Upgrade and rollback

There is no earlier public GoStrix release. Before adopting this release, save your application source and module files. To roll back, restore the previous application revision and its go.mod and go.sum. Review database changes separately before applying or reversing migrations. Future v0 releases may change public APIs.
