# Planner

Private ticket boards for Razzie Cloud. Pick a board type, name your board, and
move cards by hand. The Go service embeds PicoCSS, HTMX and the reviewed frontend;
PostgreSQL stores each owner's types, boards, cards, colors and manual ordering.

- Drag cards and entire columns, or click/tap a grip and choose **Place here**.
- Create cards inline, with optional Markdown. Click anywhere on a card for the detailed editor.
- Cards have colored top borders and an attached down-chevron for twelve colors
  in a 4×3 picker; selection saves immediately.
- Use Simple, Kanban or Weekly plan, or define a reusable type with custom columns
  and an optional Markdown description. Boards copy the type's columns.
- Board previews show column names and counts inside colored circles. Failed saves keep drafts;
  concurrent changes require an explicit reload before retrying.
- Create boards in a centered dialog. Delete boards from the board view after
  confirming permanent removal of the board and its cards.

## Run with Razzie Cloud

From the parent checkout, prepare development broker tokens with `make local-auth`,
then build/start the local stack with its documented Docker Compose workflow.
Planner is served at <http://planner.localhost:8080>; `LOCAL_PORT` changes the
shared port. It uses its own `postgres/planner` broker grant and Gateway sign-in.
Air recompiles source and embedded assets in the development container.

For a direct process, configure a PostgreSQL database and reachable Gateway:

```sh
export ORIGIN=http://planner.localhost:8080
export LANDING_ORIGIN=http://home.localhost:8080
export ACCESS_GATEWAY_URL=http://127.0.0.1:8081
# Set POSTGRES_URI, or POSTGRES_URI_FROM and broker token/CA files.
go run ./cmd/planner
```

A direct browser request without a signed Gateway assertion is rejected. Use the
parent proxy for sign-in. [Configuration, API and storage](docs/reference.md)
describe all environment variables and deployment requirements.

## Check

Run inside this repository, with Go 1.27:

```sh
go build ./...
go vet ./...
go test ./...
go test -race ./...
```

Set a disposable loopback `TEST_DATABASE_URL` and
`CHROMIUM_EXECUTABLE_PATH=/usr/bin/brave` for PostgreSQL and browser coverage.
The tests create random schemas and remove them afterward. See the
[verification record](docs/verification.md) for actual checks and limitations.

## Design previews

The [mockup screen guide](docs/mockups/README.md) retains the original browser-tab
fixtures separately from the service. Run `go run scripts/serve.go` and open
<http://127.0.0.1:8765/docs/mockups/index.html>. Those previews make no backend
writes. Production does not use sessionStorage for planner data.

## Repository and release status

This independent `github.com/razzie-cloud/planner` module is registered as the
parent's `planner/` Git submodule. Its origin is
`git@github.com:razzie-cloud/planner.git`, on branch `master`.

Commits and the local test image have not been pushed or published. Publish the
component commit before publishing a parent pin; publish a versioned GHCR image
before selecting `PLANNER_IMAGE_TAG` for Swarm. The supplied remote was reachable
and empty when checked. No deployment has run.
