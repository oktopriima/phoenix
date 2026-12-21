# PHOENIX

<!-- TODO: describe what this service does, who calls it and which tables it owns. -->

<!-- phoenix:template:start -->
## Why "Phoenix"?
In Marvel Comics, the Phoenix Force is a cosmic entity of rebirth: whatever it touches rises again from
its own ashes. This repository works the same way. It's the HTTP-only core of
[Abyss](https://gitlab.com/parknparcel/abyss), and every new API project is born from it.

## What is this?
A boilerplate for Go HTTP API services at Park N Parcel. It has the same layout and conventions as Abyss,
without the Pub/Sub consumer, the queue worker, MongoDB and the SingPost / J&T integrations.

## Creating a project

Install the CLI once:

```sh
go install github.com/oktopriima/phoenix/src/cmd/phoenix@latest
```

`go install` puts the binary in `$(go env GOPATH)/bin`, so add that folder to your `PATH`.
After that, `phoenix update` installs the latest version for you (see [Updating the CLI](#updating-the-cli)).
Then create a project:

```sh
phoenix create driver-api --module gitlab.com/parknparcel/driver-api
```

The CLI downloads this repository at the version matching the CLI and writes `./driver-api` with:

- the Go module renamed to `--module` (default: the project name)
- `phoenix` replaced by the project name in the Dockerfile, GitLab CI, `example.env`, the docs and the defaults
- the CLI, this section and other template-only parts removed
- a fresh `git init` (skip it with `--no-git`)

| Flag | Description |
| --- | --- |
| `--module <path>` | Go module path, e.g. `gitlab.com/parknparcel/driver-api` |
| `--dir <path>` | where to create the project (default: `./<name>`) |
| `--ref <ref>` | template branch, tag or commit (default: the CLI's own version, or `master` for a local build) |
| `--template <path>` | use a local checkout instead of downloading, e.g. to try template changes |
| `--no-git` | don't run `git init` |

Project names are 2-50 lowercase letters, digits and dashes, because they become the Docker image and
Kubernetes deployment name.

### Updating the CLI

```sh
phoenix update            # install the latest tagged version
phoenix update --check    # only tell me whether there is one
```

It runs `go install` for you, so it needs `go` in your `PATH` (and the CLI must be v0.1.2 or newer: older
ones don't have `update`). Because the CLI downloads the template at its own version, updating it also
updates what `phoenix create` writes. Existing projects are not changed.

- It never installs an older version than the one you have. Right after a new tag, the Go module proxy
  can still report the previous one for a few minutes; `phoenix update --direct` asks GitHub instead.
- `--version v0.1.1` installs that exact version, older or newer.
- If you use gvm or several Go versions, `go install` writes to the current Go's `bin` folder. The CLI
  tells you when that is not where the `phoenix` you ran lives.

### Adding new packages to an existing project

When the template gets a new package in `pkg/`, a project created earlier can take it without
re-creating anything. In the project folder:

```sh
phoenix pkg                       # add every pkg/ folder the project does not have yet
phoenix pkg encryption            # only pkg/encryption (several names are fine)
phoenix pkg --dry-run             # only show what would change
phoenix pkg encryption --force    # overwrite pkg/encryption with the template's version
phoenix pkg --force               # overwrite every package that differs
```

- The module path and the project name are replaced as `phoenix create` does, and Go files are gofmt'ed.
- Packages the project already has are **not touched** unless you pass `--force`; the output lists the
  files that differ. Differences in formatting only (e.g. import order) count as up to date.
- `--force` overwrites the template's files. Files the template does not have are kept, and listed.
  Packages you usually change, such as `pkg/config`, lose those changes: use `--dry-run` and git first.
- A package that imports another `pkg/` folder the project lacks brings that folder along.
- The template is the one matching the CLI (`phoenix update` first for the newest), or `--ref master`.
- Afterwards run `go mod tidy && go build ./...`. Wiring outside `pkg/` (config fields,
  `src/cmd/bootstrap`) is not copied: see the package's section in this readme.

### Generating keys

Inside a project, `phoenix generate key` fills `JWT_KEY` and `ENCRYPTION_KEY` in `.env` with 64 random
hex characters, creating `.env` from `example.env` when it does not exist. It works in any project with
those variables, not only in new ones. See [Configuration](#configuration) for the flags.

To add another key, append it to `generatedKeys` in `src/cmd/phoenix/genkey.go`.

### Releasing a template version

Tag the commit and push the tag. `go install ...@v0.2.0` then installs that CLI, which downloads the
template at `v0.2.0`, so the CLI and the template it writes always match.

```sh
git tag v0.2.0 && git push origin v0.2.0
```

The CLI lives in `src/cmd/phoenix/` and uses only the standard library.
Parts of a Markdown file that only make sense in this repository go between `phoenix:template` start
and end HTML comments; the CLI deletes them from new projects.
<!-- phoenix:template:end -->

## What's included

- **HTTP server** on [Echo](https://echo.labstack.com/), with graceful shutdown on SIGTERM
- **MySQL or Postgres** through [GORM](https://gorm.io/). The service never migrates the schema; it
  reads and writes tables that already exist
- **Redis** (optional), as a `*redis.Client` you can inject wherever you need it
- **JWT authentication** with [`oktopriima/thor`](https://github.com/oktopriima/thor): a login endpoint
  and an `Auth` middleware
- **Encryption** (`pkg/encryption`): encrypt a string in one service and decrypt it in another that has
  the same `ENCRYPTION_KEY`
- **Health endpoints** for Kubernetes: `/health` (readiness) and `/health/live` (liveness)
- **One JSON shape** for every response and error, including validation errors, unknown routes and panics
- **Request IDs** and a JSON access log (bodies are never logged), plus daily-rotating log files
- **Dependency injection** with [uber-go/dig](https://github.com/uber-go/dig)
- An **example feature** (`auth` + `user`) that goes through every layer, with tests
- Dockerfile and GitLab CI that build the image and roll it out to GKE

## Requirements

- Go 1.26+
- MySQL or Postgres
- Redis (optional)

## Project structure

```
.
├── docs/                         # notes; example-users-table.sql for the example endpoints
├── example.env                   # configuration template, copy to .env
├── pkg/                          # reusable, app-agnostic packages
│   ├── cache/                    # optional redis client
│   ├── config/                   # loads .env + environment variables into AppConfig
│   ├── database/                 # MySQL / Postgres through GORM, connection pool, SQL log
│   ├── encryption/               # encrypt/decrypt strings with ENCRYPTION_KEY, readable by other services
│   ├── health/                   # readiness / liveness checks
│   ├── httpclient/               # outbound HTTP client with a timeout
│   └── logger/                   # daily-rotating log files
├── src/
│   ├── app/
│   │   ├── domain/http/          # HTTP handlers: bind + validate request -> call usecase -> respond
│   │   ├── entity/models/        # GORM models (one per table)
│   │   ├── helper/               # small helpers (bearer header, bcrypt)
│   │   ├── modules/
│   │   │   ├── base/apperror/    # errors that carry their HTTP status
│   │   │   ├── base/repo/        # base repository (ctx-bound DB, ErrNotFound)
│   │   │   ├── base/response/    # JSON response helpers
│   │   │   └── middleware/       # Auth (JWT)
│   │   ├── repository/           # data access, one per model (contract in repository/contract/)
│   │   └── usecase/              # business logic (request/response types in usecase/<name>/dto/)
│   └── cmd/
│       ├── application/          # main entry point
│       │   ├── router/           # global middleware, health and API routes (http.go), handlers (domain.go)
│       │   └── server/           # Echo instance, validator, error handler, graceful shutdown
│       └── bootstrap/            # DI container: config, database, health, JWT, encryption, repositories, usecases, handlers
└── vendor/                       # vendored dependencies (gitignored)
```

A request flows: **`router/http.go` → `domain/http` handler → `usecase` → `repository` → database**.

| Layer | Knows about | Does not know about |
| --- | --- | --- |
| Handler | Echo, the usecase interface, `response` | GORM, SQL |
| Usecase | repository contracts, `apperror`, DTOs | Echo, HTTP status codes (except through `apperror`) |
| Repository | GORM, models | HTTP, business rules |

## Configuration

```sh
phoenix generate key   # creates .env from example.env with a random JWT_KEY and ENCRYPTION_KEY
```

Then set `MYSQL_*` (or `POSTGRES_*`) in `.env`. Without the CLI, `cp example.env .env` and fill both keys
with `openssl rand -hex 32`.

- `phoenix generate key` only fills keys that are empty or missing, so running it again is safe.
  `--force` replaces keys that are set too: tokens signed with the old `JWT_KEY` stop working, and data
  encrypted with the old `ENCRYPTION_KEY` can no longer be decrypted.
- `phoenix generate key --show` prints new keys without writing a file, e.g. for a Kubernetes secret.
  `--env .env.staging` fills another file.
- A service that must decrypt data from another service needs **that service's** `ENCRYPTION_KEY`:
  copy it instead of generating a new one.

- The config is read from `$CONFIG_PATH/.env`, or `$CONFIG_PATH/.env.<OS_ENV>` when `OS_ENV` is set.
  `CONFIG_PATH` defaults to the current directory, and a missing file is fine.
- Environment variables that are already set take precedence over the file, so in Kubernetes you can
  skip the file entirely.
- Variable names are the config path in upper case joined by `_`, e.g. `jwt.duration` → `JWT_DURATION`.

| Variable | Default | Description |
| --- | --- | --- |
| `APP_NAME` | `phoenix` | shown in the startup log |
| `APP_PORT` | `8000` | HTTP port |
| `APP_ENV` | `local` | `production`, `staging` or `local` |
| `HTTP_CORS_ORIGINS` | *(all)* | comma-separated allowed origins |
| `HTTP_BODY_LIMIT` | `2M` | maximum request body size |
| `DATABASE_SERVER` | `mysql` | `mysql` or `postgres` |
| `DATABASE_MAX_OPEN_CONNS` / `_MAX_IDLE_CONNS` | `25` / `10` | connection pool per pod. Keep `pods × MAX_OPEN_CONNS` below the database's connection limit |
| `DATABASE_CONN_MAX_LIFETIME` | `300` | seconds before a pooled connection is recycled |
| `MYSQL_*` / `POSTGRES_*` | | `HOST`, `PORT`, `DATABASE`, `USER`, `PASSWORD` (+ `POSTGRES_SSLMODE`) |
| `REDIS_ADDRESS` | *(empty)* | `host:port`; empty runs without Redis |
| `REDIS_PASSWORD`, `REDIS_DATABASE`, `REDIS_POOL_SIZE` | `""`, `0`, `10` | |
| `JWT_KEY` | **required** | signing key, at least 32 characters; the service refuses to start without it |
| `JWT_ISSUER`, `JWT_AUDIENCE` | **required** | checked on every token; the service refuses to start without them |
| `JWT_DURATION` | `3600` | access token lifetime in seconds |
| `ENCRYPTION_KEY` | **required** | key for `pkg/encryption`, at least 32 characters; login and the auth middleware use it for the token's `uid` claim |
| `LOG_DIRECTORY` | `log` | folder for the daily log files |
| `LOG_FILE`, `LOG_HTTP`, `LOG_SQL` | `app.log`, `http.log`, `sql.log` | base names of the app, access and SQL logs |
| `LOG_SQL_QUERIES` | `false` | `true` logs every SQL statement; otherwise only slow queries (>200ms) and errors |

## Usage

```sh
go run ./src/cmd/application
```

The service connects to the database at startup and exits with code 1 if it can't, or if `JWT_KEY`,
`JWT_ISSUER`, `JWT_AUDIENCE` or `ENCRYPTION_KEY` is empty. It stops on `Ctrl+C` or SIGTERM: `/health`
starts failing, in-flight requests get up to 10 seconds to finish, then the database pool is closed.

### Endpoints

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| GET | `/health` | | readiness: the database (and Redis, if configured) answer a ping within 2s |
| GET | `/health/live` | | liveness: the process answers; no dependency is called |
| POST | `/api/v1/auth/login` | | example: `{"email","password"}` → access + refresh token |
| GET | `/api/v1/users/me` | Bearer | example: the logged-in user |

To try the examples locally, create the table and user in `docs/example-users-table.sql` on a **local**
database (password `secret`):

```sh
curl -s localhost:8000/api/v1/auth/login -d '{"email":"local@example.com","password":"secret"}' \
     -H 'Content-Type: application/json'
curl -s localhost:8000/api/v1/users/me -H "Authorization: Bearer <access_token>"
```

### Responses

```json
{"code": 200, "message": "OK", "data": {...}}
{"code": 200, "message": "OK", "data": [...], "page": 1, "size": 20, "total": 134}
{"code": 422, "message": "validation failed", "errors": {"email": "required"}}
{"code": 401, "message": "invalid email or password"}
{"code": 500, "message": "internal server error"}
```

A usecase decides the status by returning an `apperror` (`apperror.NotFound("user not found")`). Any
other error becomes a 500, and its details are only written to the log, together with the request ID
(`X-Request-Id` response header).

## Adding an endpoint

Say you add `GET /api/v1/parcels/:id`.

1. **Model** in `src/app/entity/models/parcel.go`, with `TableName()` returning the existing table.
2. **Repository**: add the interface in `src/app/repository/contract/parcel_contract.go` and the
   implementation in `src/app/repository/parcel_repository.go`. Embed `repo.Base`, use `r.DB(ctx)` and
   return `repo.Translate(err)`.
3. **Usecase** in `src/app/usecase/parcel/` with its `dto/`. Return `apperror.NotFound(...)` and similar
   for outcomes the client should see, and a wrapped error (`fmt.Errorf("...: %w", err)`) for failures.
4. **Handler** in `src/app/domain/http/parcel/handler.go`: bind, `c.Validate`, call the usecase, then
   `response.Success` or `response.Error`.
5. **Register** the constructors in `src/cmd/bootstrap/repository.go`, `usecase.go` and `domain.go`, add a
   `Parcel parcel.Handler` field to `RegisteredDomain` in `src/cmd/application/router/domain.go`, and add
   the route in `router/http.go`:

   ```go
   v1.GET("/parcels/:id", d.Parcel.Show, requireAuth)
   ```

   Pass `requireAuth` to each protected route. **Don't** use `v1.Group("", requireAuth)` or `v1.Use(...)`:
   Echo then answers unknown URLs with 401 instead of 404.

6. **Test** the usecase with a fake repository, and the route in `router/http_test.go`.

`TestEveryDependencyIsRegistered` (`src/cmd/bootstrap`) fails if you forget a constructor, so a
missing registration is caught by `go test` instead of at startup in Kubernetes.

## Encryption

`pkg/encryption` encrypts a string (a token, an id, personal data) so that any service with the same
`ENCRYPTION_KEY` can decrypt it, including services created from another version of this template.

```go
func NewParcelUsecase(enc *encryption.Encryptor) ParcelUsecase { ... }

value, err := enc.Encrypt("+6591234567") // "ATL73Z37hxDgY7SZ4tJ_vnKsv0h9TCA-..."
phone, err := enc.Decrypt(value)          // "+6591234567", or encryption.ErrInvalidValue
```

- Generate the key once with `openssl rand -hex 32` and put the **same** value in every service that
  must read the data. Store it as a Kubernetes secret, not in the repository.
- **Never change the key** once data is stored with it: values encrypted with the old key can no longer
  be decrypted.
- `ENCRYPTION_KEY` is required because login and the auth middleware inject `*encryption.Encryptor`; the
  service refuses to start without it.
- The same text encrypts to a different value every time, so you cannot `WHERE column = ?` on an
  encrypted column.
- The value is URL-safe base64 and `ceil((len + 29) × 4 / 3)` characters long, e.g. 59 characters for
  15 bytes. Size the column for it.
- `Decrypt` returns `encryption.ErrInvalidValue` when the value was encrypted with another key or changed.

The format, for services in other languages:

```
key   = HKDF-SHA256(ENCRYPTION_KEY, salt = none, info = "pkg/encryption:aes-256-gcm:v1", 32 bytes)
value = base64url without padding ( 0x01 | 12-byte nonce | AES-256-GCM ciphertext | 16-byte tag )
        the 0x01 version byte is the GCM additional data
```

PHP 7.4, for example:

```php
$key = hash_hkdf('sha256', getenv('ENCRYPTION_KEY'), 32, 'pkg/encryption:aes-256-gcm:v1');
$raw = base64_decode(strtr($value, '-_', '+/'));
$plaintext = openssl_decrypt(substr($raw, 13, -16), 'aes-256-gcm', $key, OPENSSL_RAW_DATA,
    substr($raw, 1, 12), substr($raw, -16), $raw[0]); // false when the value is invalid
```

## Deploying to Kubernetes

Probes:

```yaml
livenessProbe:
  httpGet: { path: /health/live, port: 8000 }
  periodSeconds: 10
  timeoutSeconds: 3
  failureThreshold: 3
readinessProbe:
  httpGet: { path: /health, port: 8000 }
  periodSeconds: 5
  timeoutSeconds: 3
  failureThreshold: 2
```

Use `/health/live` for liveness. If liveness also pinged the database, every pod would restart during a
database outage, and restarting doesn't help.

The GitLab pipeline (`.gitlab-ci.yml`) builds the image on `master` and `production`, pushes it to
`asia.gcr.io/pnp-staging-api/phoenix`, and runs `kubectl set image deployment/phoenix` in `staging`
(and, by a manual job, in `prod`). Create the Deployment, Service and probes in `kube-config` first.

## Development

```sh
go test -race ./...
go vet ./...
gofmt -l .
```

The tests need no database or Redis. See [CONTRIBUTING.md](CONTRIBUTING.md) for conventions.
