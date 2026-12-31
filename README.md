# GoStrix

GoStrix is a modular Go HTTP runtime, CLI and set of embedded project templates. Build independent applications with typed routes, explicit feature modules and transactional background jobs.

## Install

GoStrix v0.1.0 targets Go 1.26.12 or newer on macOS and Linux. The following commands require the public tag. For an untagged checkout, use the [local setup](#generate-a-standalone-application-before-publication).

```sh
go install github.com/espitman/GoStrix/cli/cmd/gostrix@v0.1.0
gostrix version
gostrix new my-app --module example.org/my-app
cd my-app
gostrix generate module users
gostrix generate type users/user-status
gostrix generate dto users/create-user --request
gostrix generate dto users/user --response
gostrix test
gostrix run
```

Make sure the Go binary installation directory is in PATH. Visit `http://127.0.0.1:8080/readyz` to check readiness. Generated modules start without public endpoints. Register your routes explicitly.

For the library alone, run `go get github.com/espitman/GoStrix@v0.1.0` from your application module after publication. See [release notes](CHANGELOG.md) and the [MIT license](LICENSE).

## Run the sample

Use Go 1.26.12 or a compatible newer toolchain. The sample uses only in-memory documents.

```sh
go vet ./...
go test -race ./...
go run ./examples/catalog
```

From another terminal, run `curl 'http://127.0.0.1:8080/v1/documents?limit=1'` and expect `["Design"]`. The sample also exposes `/livez` and `/readyz`. Override the listener with `ADDR=127.0.0.1:9090`. The sample route is explicitly public. The protected variant is exercised in `examples/catalog/main_test.go`.

## Generate a standalone application before publication

Run this in Bash or Zsh from the repository root. The proxy is a directory of local module files. No server is started. The subshell scopes the Go environment to this example. The project is created in a fresh directory outside the repository.

```sh
(
  set -e
  read -r proxy version <<< "$(go run ./internal/localproxy)"
  go build -o "$proxy/gostrix" ./cli/cmd/gostrix
  export PATH="$proxy:$PATH" GOWORK=off
  export GOPROXY="file://$proxy,$(go env GOPROXY)"
  export GONOSUMDB=github.com/espitman/GoStrix
  cd "$proxy"
  gostrix new demo --module example.org/demo --version "$version"
  cd demo
  pwd
  gostrix generate module users
  gostrix generate type users/user-status
  gostrix generate dto users/create-user --request
  gostrix generate dto users/user --response
  gostrix generate guard users/ownership
  gostrix generate type money --common
  gostrix generate dto tenant-summary --response --common
  gostrix test -- -race
  gostrix build
  gostrix version
)
```

Keep the proxy directory to resolve this unpublished version on a clean machine. The generated module has no local replace directive. The CLI requires a POSIX system for process-group signal forwarding. Use `--dry-run` with new or generate to inspect the plan. Component generation never activates a route. Guard scaffolds deny access until their policy is implemented.

## Runtime contracts

- Create an app with `gostrix.New(opts...)`. Register constructors with Fx and keep networking in lifecycle hooks. The catalog shows private providers and explicit route registration.
- Build a registry with `router.New(chi.New(), policies)`. Use `router.ReadOperations` to extract inline OpenAPI 3 JSON operations. Supply the map in `Registry.OpenAPI` for an exact method/path and operation ID comparison. Call `Freeze` once. Choose `router.Public` or `router.Authenticated` explicitly. A guard can read a credential with `router.Header`, verify it and call `Scope.Identify`. The host owns token validation, tenant selection and access decisions.
- Set `Spec.MaxBody` explicitly for routes with bodies. Use `pipe.JSON[Input](validator.New())` for strict JSON decoding. Controllers receive typed values. Map DTOs to service inputs and map results to permitted fields.
- Use `database.Unit.Within` and pass the same work to `Work.Required`. Only the outer owner commits. Check `database.ErrUnknown` and reconcile using a receipt before replay. Bind pgx repositories with `postgres.Bind`. The host owns its queries and migrations.
- The optional queue uses `module/queue/postgres/schema.sql`. Receipt storage uses `module/database/postgres.ReceiptSchema`. Neither is applied at startup. Publish through `outbox.Publisher.Emit` within the same work. Register a handler for each receiver and event type using the job kind `receiver/type`. Handlers prepare a transaction action. Only that action may write durable effects.
- Run `go doc` against the package paths for the current exported API. See the [getting started guide](docs/getting-started.html), [architecture](docs/architecture.html), [module ownership rules](docs/modules.html#ownership) and [CLI](docs/cli.html).

## Verification

See the [K01–K21 acceptance record](docs/acceptance.md) for each check, its result and instructions for the optional PostgreSQL suite. The suite uses only connection-local temporary tables on an existing authorized local server. Set both `GOSTRIX_LOCAL_TEST_DSN` and `GOSTRIX_TEMP_TABLE_TESTS=1` to opt in. The read-only check requires only the DSN.

The default catalog keeps the documents route public and has no database requirement. The optional [exports module](examples/catalog/modules/exports/module.go) registers a protected route and a queue consumer. The [integration example](internal/acceptance/feature_test.go) shows host authorization, transaction and receipt handling, a durable job, observations and removal. Production hosts must supply their own access policy and export processor.
