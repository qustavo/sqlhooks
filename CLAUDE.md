# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

`sqlhooks` (module `github.com/qustavo/sqlhooks/v2`) wraps any `database/sql/driver.Driver` so user-supplied `Before`/`After`/`OnError` hooks run around every query/exec — for logging, timing, tracing — without changing calling code. Single root package plus optional ready-made hooks under `hooks/`.

## Commands

```bash
go test ./...                                  # unit + sqlite3 tests (MySQL/Postgres skip without DSN)
go test -run TestCompose ./...                 # single test
go test -run 'TestInterfaces/ExecerContext' .  # single subtest
go test -race -covermode atomic -coverprofile=covprofile ./...   # what CI runs
go test -bench=. -benchmem                     # benchmarks (README holds reference numbers)
golangci-lint run                              # lint (CI runs on PRs; config in .golangci.yml)
gofmt -l .
```

MySQL/Postgres integration tests run only when DSNs are set (CI uses service containers):

```bash
SQLHOOKS_MYSQL_DSN="test:test@/sqlhooks?interpolateParams=true" \
SQLHOOKS_POSTGRES_DSN="postgres://postgres:test@localhost/sqlhooks?sslmode=disable" \
go test ./...
```

sqlite3 tests need cgo (`github.com/mattn/go-sqlite3`).

## Architecture

**Wrapping flow (`sqlhooks.go`)**: `Wrap(driver, hooks)` returns `*Driver`. `Driver.Open` opens the real conn, then returns a wrapper type chosen by which optional interfaces the underlying conn implements:
- `ExecerQueryerContextWithSessionResetter`, `ExecerQueryerContext`, `ExecerContext`, `QueryerContext`, or plain `*Conn`.

This matters because `database/sql` probes conns with type assertions — the wrapper must expose *exactly* the capabilities the real driver has (e.g. advertising `ExecerContext` for a driver without it would break the fallback to prepare/exec). When adding support for a new `driver.*` optional interface, add a new `isX` check and wrapper combination in `Open`, plus a case in `sqlhooks_interface_test.go` (uses a `fakeDriver` keyed by DSN string to build conns with specific interface sets).

Underlying conns **must** implement `driver.ConnBeginTx`, else `Open` errors.

**Hook invocation**: `ExecerContext.ExecContext`, `QueryerContext.QueryContext`, `Stmt.ExecContext`, `Stmt.QueryContext` all follow the same pattern: `Before` (its returned ctx is passed on) → real call → on error `handlerErr` → `OnError` (only if hooks implement the optional `OnErrorer` interface) → otherwise `After`. `After`'s returned ctx is discarded. Non-context legacy methods (`Exec`, `Query`, `Prepare`, `Begin`) pass through without hooks. Prepared statements are hooked via `Conn.PrepareContext` wrapping the stmt in `*Stmt` that remembers the query string.

**Build tags**: `sqlhooks_1_10.go` / `sqlhooks_pre_1_10.go` split `driver.SessionResetter` support by `go1.10` build tag.

**Compose (`compose.go`)**: `Compose(hooks...)` runs every hook in order even if earlier ones fail; multiple errors become `MultipleErrors`. `OnError` errors equal to the original cause are not counted as new errors.

**Bundled hooks**: `hooks/loghooks` (logs query/args/duration) and `hooks/othooks` (OpenTracing child spans; no-op if no parent span in ctx). Each has `examples/main.go`.

**Tests**: `sqlhooks_test.go` defines a reusable `suite` (`newSuite(t, driver, dsn)`) with `TestHooksExecution`, `TestHooksArguments`, `TestHooksErrors`, `TestErrHookHook`; per-driver files (`sqlhooks_{sqlite3,mysql,postgres}_test.go`) run that suite against real drivers. Each suite registers a uniquely named driver (timestamp-suffixed) since `sql.Register` panics on duplicates.

## Conventions

- Module path is `/v2`; keep the major-version suffix in imports.
- Lint disables staticcheck SA1019 (deprecated `driver.Execer`/`Queryer` are intentionally supported).
- CHANGELOG.md tracks releases.
