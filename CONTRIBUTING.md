# Contributing to Phoenix

Maintainer: `@oktopriima`

Read the [readme](readme.md) first. It covers what the service does, how it's laid out and how to
configure it.

## Getting started

1. Install Go 1.26+.
2. Create your config and point it at a **local** database:

   ```sh
   cp example.env .env
   # set MYSQL_* (or POSTGRES_*), then JWT_KEY and ENCRYPTION_KEY,
   # each to its own value from: openssl rand -hex 32
   ```

3. Run it:

   ```sh
   go run ./src/cmd/application
   ```

> Never point a local run at a staging or production database. That includes a `kubectl port-forward`
> that happens to be open on `localhost:3306`.

## Branches and merge requests

- `master` is the main branch. Don't push to it directly.
- Branch from `master` (`feature/parcel-endpoint`, `fix/login-timeout`) and open a merge request into
  `master`.
- Keep each merge request to one change.

## Commit messages

Short, imperative, capitalised, with no trailing period:

```
Add parcel detail endpoint
Return 404 when the user no longer exists
```

## Where code goes

| You are adding… | Put it in |
| --- | --- |
| An HTTP handler | `src/app/domain/http/<name>/` + a route in `src/cmd/application/router/http.go` |
| Business logic | `src/app/usecase/<name>/` |
| Request / response types | `src/app/usecase/<name>/dto/` |
| Database access | `src/app/repository/` (contract in `repository/contract/`) |
| GORM models | `src/app/entity/models/` |
| Reusable, app-agnostic code | `pkg/` |

Register every constructor with `ProvideAll` in `src/cmd/bootstrap/`. Every handler also needs a field in
`RegisteredDomain` (`src/cmd/application/router/domain.go`).

## Code conventions

- **Handlers hold no business logic.** They bind, validate, call one usecase method and respond.
- **Usecases decide the HTTP status through `apperror`.** Return `apperror.NotFound(...)`,
  `apperror.Unauthorized(...)` and the like for outcomes the client should see. Return a wrapped error
  (`fmt.Errorf("find parcel %d: %w", id, err)`) for failures, which become a 500 and are logged.
- **Repositories return `repo.ErrNotFound`, never `gorm.ErrRecordNotFound`**, so usecases don't import GORM.
- **Never return a model from a handler.** Map it to a DTO so columns like password hashes never leak.
- **Never log request or response bodies.** They hold passwords and tokens.
- **Never call `log.Fatal*` or `panic` in a handler, usecase or repository.** Return the error.
- **The service never migrates the schema.** Tables are owned by the database. Don't call `AutoMigrate`.
- **Protect routes with `requireAuth` per route**, not with `Group(..., requireAuth)` (see the readme).
- Run `gofmt -w` on the files you touch.

## Configuration changes

When you add a setting:

1. Add the field to `AppConfig` in `pkg/config/app.go`. The env name is derived from the `mapstructure`
   path. Add a default in `setDefaults` if it has one.
2. Add it to `example.env` with a safe placeholder.
3. Add it to the configuration table in the readme.

Never commit `.env` files or real credentials.

## Dependencies

```sh
go get <module>@<version>
go mod tidy
go mod vendor   # only if you build from vendor/
```

Commit `go.mod` and `go.sum`.

<!-- phoenix:template:start -->
## Changing the template or the CLI

The CLI in `src/cmd/phoenix/` copies this repository into new projects. `go test ./src/cmd/phoenix/`
generates a project from your working copy and runs `go vet` and `go test` inside it, so a template change
that breaks new projects fails there. To try the CLI by hand:

```sh
go run ./src/cmd/phoenix create try-api --template . --dir /tmp/try-api
```

A new template version reaches users when you push a tag (see the readme).
<!-- phoenix:template:end -->

## Before opening a merge request

- [ ] `go test -race ./...` passes, and new usecases and routes have tests
- [ ] `go vet ./...` shows no warnings
- [ ] `gofmt -l .` lists none of your files
- [ ] New settings are in `AppConfig`, `example.env` and the readme
- [ ] No secrets, `.env` files or debug leftovers in the diff
