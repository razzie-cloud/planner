# Planner service reference

## Data and behavior

Gateway owns accounts and sign-in. Every application request verifies the signed
v4.public assertion, including its issuer, audience, expiry, UUID/name and method/
URI binding. Unsigned identity headers never grant access. Every database lookup
and mutation includes that UUID, including for administrators.

PostgreSQL is authoritative. `board_types` stores immutable custom templates;
Simple, Kanban and Weekly plan are built-in starting points. `boards` stores each
board as a JSONB document, with a separate durable revision and owner/id key.
A board copies the selected type and column names at creation. The overview puts
pinned boards first, with newest saved activity first within each group, across
pagination. The sidebar lists all boards by newest saved activity. Creation and
successful board/card edits count as activity; pinning/unpinning, viewing a board,
failed changes and idempotent creation retries do not. Pins persist in the board's
JSON document; historical boards default to unpinned. A separate overview index
supports pin/activity ordering while the sidebar keeps its activity index.
Existing boards start with their creation time because earlier activity was not
recorded. Columns have stable
UUIDs; a card's position within its column is determined by the document's order.

Mutations lock one owner-scoped board row, check the submitted revision, apply the
change and commit a new revision. Column moves remap card positions atomically.
No external sorting, background worker, Redis, S3 or per-replica state is involved.
Multiple replicas share PostgreSQL without affinity. Back up the entire database,
including Goose migration metadata. Append migrations; do not rewrite applied SQL.

Creation uses browser-generated UUIDs so an unchanged retry after a lost response
does not create another board/type/card. Stale board mutations return 409. The UI
keeps the draft and offers **Reload board**; reload retains a composer in the same
stable column and requires the user to retry deliberately. No automatic replay
chooses a different destination after another user's tab reordered columns.

Limits are 100 characters for board/type names, 80 per column name, 160 for card
titles, 10,000 for descriptions, 1–64 columns, 200 custom types per owner and
8 MiB per board. Operator-configured limits default to 256 boards per owner and
1,024 cards per board. Requests are bounded to 64 KiB; board overview pages
contain at most 50 boards. Limits are positive integers and apply only to new additions; lowering them
preserves existing boards/cards and allows editing, moving and deletion. Creation
retries remain idempotent at capacity, and concurrent creates cannot exceed the
limits. The 8 MiB document bound still applies when the card limit is raised.

## Routes

| Method | Route | Purpose |
| --- | --- | --- |
| GET/HEAD | `/` | Redirect to boards |
| GET/HEAD | `/boards?page=N` | Owner's board overview |
| GET/HEAD | `/boards/{id}` | A complete board |
| GET/HEAD | `/types` | Built-in and owner's custom types |
| GET/HEAD | `/api/boards/{id}` | Current board for explicit conflict reload |
| POST | `/api/types` | Create `{id,name,description,columns}` |
| POST | `/api/boards` | Create `{id,name,type_id}` |
| POST | `/api/boards/{id}` | Apply a revision-checked change |
| POST | `/api/boards/{id}/delete` | Delete the owner’s board with `{revision}` |
| GET/HEAD | `/static/*` | Public embedded bundles, after host validation |
| GET/HEAD | `/healthz`, `/readyz` | Private liveness/cached PostgreSQL readiness |

Mutation JSON uses a `kind` of `create_card`, `edit_card`, `color`, `move_card`,
`move_column`, `rename_board`, `pin_board`, `color_names` or `delete_card`, plus `revision`.
The `color_names` change replaces the board's optional color-name map, keyed by
the twelve standard color identifiers (for example `{"Gold":"Priority"}`). Names
are trimmed and bounded to 80 Unicode characters; empty/omitted names restore
standard color tooltips. Names are user content, stored on that board only, and
never change color identifiers or board types.
Pinning uses the boolean `pinned` and the same owner-scoped revision lock as edits.
Renaming uses `name` (trimmed, 1–100 characters); deleting a card uses its `id`.
Cards use `id`; destinations use `column_id` and
an optional `before` card/column UUID (empty means end). Only the fields required
by that operation are used; full client board documents are never accepted.
POST requires one exact configured `Origin`, JSON content type, bounded bodies
and a valid signed identity. Unknown JSON fields and trailing content are rejected.

HTMX navigation swaps the complete app/sidebar region, retains the shared header,
updates history and uses fresh restoration rather than cached private snapshots.
The sidebar lists all of the owner's boards beneath “Your boards”, with a small
indent and the current board highlighted, independently of overview pagination.
Unsaved forms guard navigation. Markdown uses the vendored CommonMark safe renderer;
raw HTML and dangerous links are omitted and images show alt text without fetching.
Board and card surfaces open their destination/editor and show gold hover/focus
outlines; nested controls and Markdown links retain their actions. Descriptions
render safe Markdown directly on cards. A colored top border joins a down-chevron
color tab. The twelve-color popup uses a four-column native popover and CSS anchors.
Overview columns count cards inside their color circles. Board creation uses a
centered native dialog, including when started from a type.

**Delete board** directly below the board on the left asks for confirmation before
permanent removal of the board and all cards, then checks the owner and revision
under the same row lock as edits. Stale deletion requires explicit reload and
confirmation again.

The pen beside the board name opens **Rename board**. Renaming updates the
heading, sidebar and browser title together. The card editor offers **Delete card**
with permanent-deletion confirmation. Both actions check the current board
revision. Failed changes keep drafts. Dialog reload controls fetch the current
state for an explicit retry.

### Board views

**Columns** and **List** are available on every board. With no saved choice,
Planner opens List through 760 px and Columns on wider screens. The tab remembers
the selected view, column UUID and color separately for each board in session
storage. Viewing and filtering leave the board revision and activity unchanged.

List follows the manual column order and the card order within each column.
Select the column name on a card to move it to the end of another column.
This uses the same revision-checked move as drag and keyboard placement.
The confirmation names the destination even when the card leaves the filtered
list. Switch to Columns for precise placement and column reordering.

The color filter applies in both views. List also filters by column. Columns
shows every column and remembers the selection for the next visit to List.
**Clear filters** resets the filters in the current view. In List, the inline
composer also lets you choose a destination and starts with the active color.
In Columns, new cards still default to Slate. Changing views or filters keeps
the current draft and its destination.

**Color filter** opens the twelve-color picker. Choosing a color replaces the
overlapping swatches with that color and its name. **All colors** clears the
color selection. **Name colors** opens a dialog
for optional board-specific tooltips. Filter swatches, card color controls and
the editor show saved names alongside the localized standard colors. Saves use
the normal revision lock and preserve drafts on errors for explicit retry.

The inline composer and color picker stay inside the app region so navigation
removes them, including after saving, canceling or moving columns. Overview pin
buttons remain independently clickable within each whole-board tile.
Themes follow browser preference.
No CDN, frontend build or inline script/style is needed.

## Localization

The browser's `Accept-Language` selects the UI language, with English fallback.
English source copy and Hungarian translations share `internal/web/locale/hu.json`
across server templates, browser messages and API errors. BCP 47 catalog filenames
register languages automatically. Responses preserve private caching and include
`Content-Language` and `Vary: Accept-Language`; HTMX swaps refresh browser copy.

Built-in type previews and newly copied built-in boards follow the UI language.
New built-in boards persist a `builtin_type` provenance marker in their existing
JSON document; no schema migration is required. Historical board labels and
custom names/descriptions/columns remain saved user content. Color values, UUIDs
and revisions retain their API spelling. Draft, reload and movement behavior is
unchanged. Catalog tests and built-in-source coverage run in the ordinary suite.

## Configuration

| Environment variable | Flag | Meaning |
| --- | --- | --- |
| `SERVICE_PORT` | `--port` | Listener port, default 8080 |
| `ORIGIN` | `--origin` | Required exact public app origin/audience |
| `LANDING_ORIGIN` | `--landing-origin` | Cloud-home link, default https://razzie.cloud |
| `ACCESS_GATEWAY_URL` | `--access-gateway-url` | Required private/public Gateway key-discovery URL |
| `POSTGRES_URI` | `--postgres-uri` | Direct database URI; takes precedence over discovery |
| `POSTGRES_URI_FROM` | `--postgres-uri-from` | Broker URI discovery endpoint |
| `POSTGRES_PASSWORD_FILE` | `--postgres-password-file` | Optional direct database password file |
| `BROKER_TOKEN_FILE` | `--broker-token-file` | Scoped broker token file |
| `BROKER_CA_FILE` | `--broker-ca-file` | Broker TLS CA file |
| `MAX_BOARDS` | `--max-boards` | Maximum boards per owner; default 256 |
| `MAX_CARDS_PER_BOARD` | `--max-cards-per-board` | Maximum cards (tasks) across all columns of a board; default 1024 |
| `LOG_LEVEL` | `--log-level` | DEBUG, INFO, WARN or ERROR; default INFO |

Startup has a bounded discovery/connect/migration/key-fetch deadline. Health checks
run in the background with two-second dependency deadlines, ten-second intervals
and thirty-second stale-result expiry. The binary's `healthcheck` subcommand probes
loopback readiness. JSON logs classify failures without backend error text,
credentials, board titles or descriptions. Normal traffic and healthy probes are quiet.

## Platform and release

Parent Compose builds the dev image with read-only source mounts and a dedicated
build cache. Caddy strips supplied identity and calls ordinary `/forward_auth`
for every non-asset path. The exact local app origin is on Gateway's allowlist.

Swarm uses `ghcr.io/razzie-cloud/planner:${PLANNER_IMAGE_TAG}` with two replicas,
private PostgreSQL discovery and a dedicated broker token/CA mount owned by UID
10001. Its image tag is selected/exported with the other first-party apps. The
landing app list includes Planner using its dedicated board-and-cards icon preset. Updating
the Swarm app-list config uses the new `landing_apps_v6` name.

Publish the component and infra commits before parent pointers. Image publishing
runs on explicit Git tags; no tag, push or deployment is implied by validation.
