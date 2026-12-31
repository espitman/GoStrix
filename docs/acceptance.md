# GoStrix local acceptance record

This record covers the v0.1.0 candidate based on 1d2786b. The decision in each row applies to the stated local scenario. The runtime was built on Darwin arm64 with Go 1.26.12, Fx 1.24.0, Chi 5.5.0, pgx 5.14.1 and PostgreSQL 14.18. The local checks precede public tag verification.

## Results

The full race-enabled suite completed with 58 passing tests and subtests, zero skipped and zero failed. The integration, router, queue, database and WebSocket packages also completed ten consecutive race-enabled runs. The Go module integrity check, static analysis and package build passed.

| Gate | Required behavior | Evidence and observed result | Decision |
|---|---|---|---|
| K01 | Preserve the direction of dependencies. | TestK01K02PackageBoundaries inspected the production package graph. Domain packages were independent of HTTP, persistence drivers, DTOs and Fx. No cross-feature imports of private implementation packages were found. | Pass |
| K02 | Keep runtime and development packages separate. | TestK01K02PackageBoundaries checked transitive runtime imports and the owning Go module. The CLI and sample built separately. The standalone consumer built with a versioned dependency. | Pass |
| K03 | Reject unknown keys and invalid destinations without leaking values. | TestConfig, TestK03InvalidDestinations and TestAtomicConfig rejected invalid settings and stale swaps. Rejected values stayed out of errors. | Pass |
| K04 | Detect duplicate module registrations. | TestIsolation and TestK04ApplicationScopedNames rejected duplicates within one registration and across separate option sets. Independent apps could reuse the same name. | Pass |
| K05 | Catch graph errors before starting. | TestK05InvalidGraphs exercised missing, cyclic, ambiguous and private providers with both graph validation and construction. | Pass |
| K06 | Make time, identifiers and observations controllable. | TestK06Determinism checked repeatable clock and ID output, copied traces and cancellation. The graph test excluded testkit from production. | Pass |
| K07 | Record one correlated, sanitized outcome. | TestK07SafeOutcome checked request and unmatched-route failures, secret removal, attempt IDs and metric counts. TestReadiness and TestParallel covered dependency health and concurrent observations. | Pass |
| K08 | Reverse successful startup and bound shutdown. | TestIsolation, TestK08DrainAndRestart and TestK08QueueDrain exercised partial startup failure, independent instances, active request completion, forced cancellation, port reuse and stopping reservations before draining jobs. | Pass |
| K09 | Validate versioned routes against the operation set. | TestK09OperationSet and TestRouteContracts rejected duplicate variables, ambiguous patterns, version mismatches, invalid schemas, extra and missing operations and mismatched operation IDs. | Pass |
| K10 | Retain request context and isolate later attempts. | TestK10CancellationAndScope propagated cancellation into a live controller and rejected detached continuation contexts. TestK18TimeoutAndFreshContext confirmed a fresh worker context after expiry. | Pass |
| K11 | Reject before body access and require all permissions. | TestGuard, TestDocuments and TestK11AllPermissionsBeforeBody observed 401, 403 and success. Denied requests never reached the input parser. | Pass |
| K12 | Execute wrappers in declared order and unwind once. | TestPipeline, TestOnce and TestK12FailureUnwind verified ordered entry, reverse cleanup, failure preservation and rejection of second and late continuations. | Pass |
| K13 | Parse bounded inputs and map only permitted fields. | TestPipeline and TestK13PresenceAndOutput covered nested duplicate keys, unknown fields, extra documents, size limits, absent fields, null and zero values. TestDocuments and TestK21OptionalExports exercised typed mapping. | Pass |
| K14 | Apply local filters first and avoid duplicate responses. | TestFilterOrder and TestK14SingleFallback verified route precedence and a single sanitized response after a filter panic. | Pass |
| K15 | Roll back failed nested work and release the connection. | TestK15PostgresRollback used one database connection for nested failure, cancellation and a later successful write. TestUnit and TestK15RetryBudget checked panic cleanup, commit classification and retry limits. | Pass |
| K16 | Reconcile repeated intent safely. | TestK16ReceiptReconciliation committed a real transaction, simulated a missing acknowledgement at the driver boundary, replayed the result and rejected changed input. TestK16ConcurrentReceiptLock observed SQLSTATE 55P03 on a competing connection. TestK16IgnoredFailureRollsBack rejected a swallowed error. | Pass |
| K17 | Dispatch only due work in stable order. | TestTick and TestK17OrderingAndCatchUp verified deadline and name ordering, catch-up, future exclusion and preservation of failed deadlines. | Pass |
| K18 | Protect job effects with valid ownership and sequence order. | TestK18LeaseAndOrder expired a lease using the database clock. A stale attempt could neither renew nor commit its effect. Quarantine blocked the successor until authorized, audited recovery. TestK18LostRenewal and TestWorker exercised cancellation and retry outcomes. | Pass |
| K19 | Redeliver a committed message without duplicating effects. | TestK19PostCommitRedelivery verified rollback before publication, two independent receivers, lost acknowledgement, new attempt IDs and one effect per receiver. TestSyncRollback and TestOverflow covered local failure and notification pressure. | Pass |
| K20 | Preserve proxy bytes and guard protocol upgrades. | TestProxy, TestK20ProxyIdentityAndBytes, TestK20ProtectedStream and TestEchoAndStop verified byte preservation, identity-header stripping, upstream failure, denied handshake, authenticated upgrade, closure after panic and shutdown. | Pass |
| K21 | Add and remove a feature entirely through public bindings. | TestK21OptionalExports composed the catalog without, with and again without exports. It checked queue availability, transactional authorization, receipt replay, conflict, one job effect, trace visibility, handler removal and continued access to the documents route. | Pass |

## Reproduction

Run from the repository root. The default suite skips database checks unless explicitly configured. The database tests require an authorized existing local PostgreSQL server with a numeric loopback address. Supply the connection settings through the environment. Keep credentials out of tracked files.

```sh
go mod verify
go vet ./...
go build ./...
(
  export GOSTRIX_LOCAL_TEST_DSN='host=127.0.0.1 dbname=postgres sslmode=disable'
  export GOSTRIX_TEMP_TABLE_TESTS=1
  go test -race -count=1 ./...
  go test -race -count=10 ./internal/acceptance ./router ./module/queue ./module/database ./module/websocket
)
```

The database tests use connection-local temporary tables and a search path limited to pg_temp and pg_catalog. No persistent schema, database copy, new database or destructive fixture is required. Independent sessions cannot share temporary tables. The contention test therefore measures actual PostgreSQL advisory lock behavior across sessions. Row visibility across multiple production workers and a physical network outage were outside this run.

## Independent consumer

The CLI generated an application with two modules and every component kind. The application built and tested with GOWORK=off and no replace directive. A local version upgrade succeeded. A separate unavailable-version check preserved the original go.mod and go.sum. Both the catalog and the generated app restarted twice on their respective ports. The document list returned ["Design"] and the generated readiness endpoint returned HTTP 200.

The versioned installation rehearsal used an isolated module cache and local proxy. The CLI reported v0.1.0 and generated an application pinned to v0.1.0. The consumer built and passed its race-enabled tests without a workspace or replace directive. Run `scripts/check-release.sh v0.1.0` to repeat this check. Public proxy resolution must be tested separately after tagging.

The release dependency scan reported no known vulnerabilities. Four CLI archives target macOS and Linux on amd64 and arm64. Native execution was checked on macOS arm64. Cross-compilation and archive integrity checks do not establish runtime behavior on the other targets.
