# Planner verification

Checked 3–4 December 2026 against the working service and reviewed design.

## Passed

- `go build ./...`, `go vet ./...` and formatting checks in Planner.
- `go test ./...`: 90 checks passed across 12 packages, with disposable PostgreSQL
  and Brave/Chromium enabled. `go test -race ./...` passed the same 90 checks.
- Database checks cover owner isolation, custom types, persisted descriptions and
  colors, idempotent creation retries, competing revision updates and column/card
  association. Tests create/drop random schemas; no production database is used.
- Production browser checks render boards, overview and types in light/dark at
  320, 390, 768 and 1440 pixels (24 layouts). They exercise real handlers and
  PostgreSQL: custom type/board creation, inline cards, swatches, detailed edits,
  native card dragging, card/column placement, persistence after reload, stale
  revisions, retained drafts, stable-column reload, shell navigation, draft guards
  and fresh Back/Forward restoration under the production CSP.
- Twelve production screenshots were captured and representative desktop/mobile
  views visually reviewed. Examples: [board](screenshots/board-light-desktop.png),
  [mobile overview](screenshots/boards-dark-mobile.png),
  [types](screenshots/types-dark-desktop.png).
- The independent design regression passed both themes at four widths (32 layouts),
  with 420 local GETs and forty refreshed screenshots. No draft values or files
  were sent. The mockups now use Planner's own CDP harness and run independently
  of sibling repositories.
- Runtime and Air development images built on the verified local Docker daemon:
  `razcloud-planner:test` and `razcloud-planner:dev`. No image was published.
- Parent Compose and its legacy broker-auth override validated using `.env.example`.
  Raw Swarm Compose interpolation and `make config` validated with example settings
  and placeholder image tags; no operator environment was overwritten.
- Infrastructure helper: all 133 isolated tests passed, including Planner's scoped
  PostgreSQL grant, token UID 10001, two-replica readiness and policy lifecycle.
- Image-tag selection and development broker-token fixtures passed, including the
  new Planner token and preserved existing tokens. Shell syntax checks passed.
- The actual custom Caddy binary passed the existing loopback fixture with Planner's
  routes included: public bundle caching, protected pages, admin denial, expiry,
  reload/restart and disabled-cache behavior.
- Exact logo/favicon/account-header copies, mockup local references/IDs and Git
  whitespace checks passed. Go dependencies were tidied and license inventory
  regenerated for the linked service modules.

The local Docker daemon could not create bridge interfaces. The disposable
PostgreSQL container instead used host networking with `listen_addresses=127.0.0.1`
on an unused test port, without a volume. Fixture browsers, Caddy servers and the
database container were stopped afterward. Sandbox socket restrictions required
running loopback/browser checks outside the filesystem sandbox.

## Planner UI follow-up — 4 December 2026

- Build and vet passed. Full and race suites each passed all 101 checks across
  twelve packages with disposable loopback PostgreSQL and Brave/Chromium enabled.
- Browser checks cover light/dark at 320, 390, 768 and 1440 pixels: the overview,
  board and type pages, centered board-creation dialogs and the twelve-color
  4×3 picker. Twenty production screenshots were captured/refreshed; representative
  light/dark desktop/mobile pages, dialogs and popovers were visually reviewed.
- Confirmed whole-tile mouse navigation with a gold hover outline, card-body
  editing and gold focus outlines, Markdown lists/emphasis with independent links,
  safe Markdown previews, four-column arrow-key movement and Escape/focus return.
  New colors persist after reload; previews count each column by color.
- Confirmed deletion cancellation, retained board on failed save, stale-revision
  rejection, explicit reload/reconfirmation, successful deletion, shell/URL updates
  and the last-board empty state. HTTP/database tests reject unsigned requests,
  wrong Origin, other owners, malformed input and stale revisions, and serialize
  concurrent deletion with edits without resurrecting deleted boards.
- Existing drag/placement, stable-column drafts, conflicts, navigation/history
  and production CSP checks still pass. No dependencies or migrations were added.

This follow-up used a temporary PostgreSQL container without volumes. It did not
restart the local application stack, publish images or deploy. Static mockup pages
retain the earlier proposal; current previews are in `docs/screenshots/`.

The footer simplification removed the slogan from all three production screens
and both themes of the static concepts. Build/vet and all 101 race-suite checks
passed; production screenshots were refreshed. The mockup browser check passed
32 layouts and 420 local GETs, refreshing its previews. The shared project/brand
guidance now requires slogans to serve a clear user purpose.

The overview heading now uses only “Your boards”, removing its decorative
introductory line and subtitle from production and both mockup themes. Build,
vet, all 101 race-suite checks and the 32-layout mockup browser check passed;
production/mockup previews were refreshed and the mobile result visually checked.

The sidebar now lists all owner-scoped board names under “Your boards” on every
screen, including boards beyond the overview's 50-item page, with a left indent
and current-board highlighting. Build/vet and the full/race suites passed all
102 checks using disposable loopback PostgreSQL and Brave. Coverage includes
empty lists, escaped names, ownership, direct/HTMX views, board switching and
the existing draft/history guards. Both themes passed at 320/390/768/1440 pixels;
production previews were refreshed and desktop/mobile examples visually checked.

## Remaining acceptance and release work

Live Gateway passkey/SSO, sign-out revocation, actual Swarm rollout, other browser
engines and physical touch hardware were not exercised. Signed-identity/key-refresh
and request-binding behavior are covered by the reused verifier tests; browser
fixtures sign requests using a local test issuer. The Caddy fixture uses authored
auth responses, not a live Gateway session.

No release tag, push, GHCR publication or deployment ran. The Planner and infra
component commits are local. Publish them before publishing parent pins, then
publish/select `PLANNER_IMAGE_TAG` before deploying. Local use also needs
`make local-auth` to generate the newly added `planner.token` before Compose starts.

## Board renaming and task deletion — 8 December 2026

- Build, vet, full tests and race tests passed: 114 checks across twelve packages,
  using disposable loopback PostgreSQL and Brave/Chromium.
- Rename board uses a focused dialog and updates the heading, sidebar and browser
  title. Delete card lives in the task editor and asks for permanent-deletion
  confirmation. Both reuse owner-scoped row locking and revision checks without
  migrations or dependencies.
- Coverage checks trimmed/invalid names, deleting missing and last cards, retained
  order, unsigned/wrong-origin requests, owner isolation, stale revisions and
  durable results. Browser checks cover cancellation, failed saves/deletions,
  explicit conflict reloads, preserved drafts, deliberate retry and focus return.
- Both themes passed at 320/390/768/1440 pixels under production CSP. Board and
  color-picker screenshots were refreshed, with new rename/editor previews;
  representative desktop/mobile views were visually inspected.
- No live Gateway, production data, deployment or other browser engines were used.

## Board activity ordering — 9 December 2026

- Build, vet, full tests and race tests passed: 122 checks across twelve packages,
  using disposable loopback PostgreSQL and Brave/Chromium.
- Overview pagination and sidebar use newest saved activity first. Coverage checks
  every board/card change, owner isolation, viewing, failed/stale changes and
  idempotent board/card creation retries. Browser checks confirm immediate sidebar
  reordering after a successful save and unchanged order after navigation/failure.
- The append-only migration preserves existing creation timestamps as initial
  activity, initializes activity on new boards and indexes owner/activity/id.
  An isolated migration fixture checked historical backfill and timestamp ties.
- Existing browser layouts passed both themes at 320/390/768/1440 pixels under
  production CSP; representative desktop/mobile screenshots were visually checked.
  No markup or styling changed, so existing preview files are retained.
- No live Gateway, production data, deployment or other browser engines were used.

## English and Hungarian UI — 10 December 2026

- Added 159 shared server/browser messages covering navigation, dialogs, built-in
  type previews, movement, colors, counts, validation and API failure paths.
  User-authored and historical saved labels remain literal. New built-in board
  copies preserve their template provenance without a database migration.
- Build, vet, full race tests and the local production image build passed.
  PostgreSQL fixtures used an isolated disposable loopback container.
- The complete English browser workflow passed in both themes. Hungarian checks
  passed boards/types/board views at 320/390/768/1440 pixels in both themes, with
  production CSP, field-edge/button-height geometry and inspected screenshots.
  They exercise creation, card save, color labels, keyboard movement, swaps and
  canceled navigation preserving drafts. Browser copy uses the same catalog as
  server templates and errors.
- Ordinary Go tests cover third-language discovery, negotiation, catalog coverage,
  built-in sources, custom-name preservation and translated page/error responses.
  Parent localization checks cover placeholders and raw template copy.
- Screenshots are temporary validation artifacts. No live Gateway, production
  database, touch hardware, publication or deployment was used.


## Color filters, pinned boards and composer cleanup — 10 December 2026

- Build, vet and the full race suite passed: 145 checks across twelve packages,
  using disposable loopback PostgreSQL and Brave/Chromium. Parent
  `make test-localization` passed for all eight apps and configured Landing cards.
- Board actions now read New card, Filter, Rename board, Delete board. The shared
  twelve-color popover filters visible cards, updates counts and shows the chosen
  circle on Filter; All colors restores the full board. Filtering preserves manual
  order and composer drafts. Arrow-key navigation, Escape/focus return, no-match
  results, and saving a default Slate card while filtered are covered.
- Owner-scoped, revision-checked pins persist in the existing board JSON. The
  overview orders pins first and saved activity within each group, including
  across the 50-board page boundary. Pinning does not change saved activity.
  A new additive index supports overview ordering; the existing sidebar activity
  index remains. API tests cover unsigned/wrong-origin requests, other owners,
  malformed flags, conflicts and unpinning. Browser checks cover failures,
  explicit conflict reload/retry, independent pin controls and shell retention.
- The inline composer and color picker stay inside the app's replaceable region.
  Saving, canceling, filtering and column reordering preserve the right form;
  accepted navigation removes it without duplicate IDs or a leftover bottom box.
  Canceled navigation preserves drafts. Successful card deletion also clears its
  draft guard before navigation, without waiting for the queued dialog close event.
- English/Hungarian and light/dark checks passed at 320, 390, 768 and 1440 pixels
  under production CSP. Button heights, viewport bounds, picker geometry and
  screenshots were checked; action wrapping keeps tablet titles readable.
  Affected production previews were refreshed; filter/pin validation screenshots
  are also available as temporary artifacts.
- No live Gateway, production data, other browser engines, physical touch hardware,
  publication or deployment was used. The disposable database container was stopped.

## Configurable capacity — 12 December 2026

- Added positive `MAX_BOARDS`/`--max-boards` (256 per owner) and
  `MAX_CARDS_PER_BOARD`/`--max-cards-per-board` (1024 across a board's columns).
  Per-owner advisory locking serializes board creation; card creation keeps the
  existing board row lock. Existing data remains editable above lowered limits.
- Build, vet, full tests and race tests passed with disposable loopback PostgreSQL.
  Coverage includes configuration precedence/validation, concurrent capacity,
  owner isolation, retries at capacity, deletion freeing slots, localized HTTP
  errors, and raising/lowering the card limit. Browser checks were not enabled
  for this batch; the existing 8 MiB board bound remains in force.
- No migration, dependency, publication or deployment was needed.

## Board action alignment — 12 December 2026

- Centered the active filter circle beside its text and restored “+ New card”
  using the existing English/Hungarian catalog entries.
- Build, vet, full race suite with PostgreSQL/Brave and parent localization checks
  passed. Browser checks cover both languages/themes at 320/390/768/1440 pixels,
  including circle/text centerlines, adjacent button heights, keyboard filtering,
  swaps and retained drafts under production CSP. Temporary desktop/mobile
  screenshots were visually inspected.

## Per-board color names — 12 December 2026

- **Filter → Name colors** edits optional names for all twelve colors on the
  current board. Filter/card/editor swatches and card color controls show names
  beside the standard localized color. Blank fields restore defaults. Names are
  bounded user content, independent of board types and other boards; color
  identifiers remain unchanged. The optional JSON field needs no migration.
- Build, vet, full suite and race suite passed all 163 checks across twelve
  packages with disposable loopback PostgreSQL and Brave. Parent
  `make test-localization` passed. Tests cover validation, ownership, durability,
  clearing, unchanged card colors, activity ordering and stale-write rejection.
- Browser checks passed in English/Hungarian, light/dark at 320/390/768/1440
  pixels under production CSP. Checked field edges, control heights, color-label
  centerlines/containment, safe tooltip text, cancellation/Escape and focus return,
  preserved composer and dialog drafts, failed saves, conflict reload and explicit
  retry. Reviewed desktop/tablet/mobile screenshots; widened the label column
  after review so the Hungarian Orange label fits beside its field at 320 pixels.
- Refreshed affected board/dialog previews and saved new name-dialog examples:
  [English desktop](screenshots/color-names-light-desktop.png),
  [English mobile](screenshots/color-names-dark-mobile.png),
  [Hungarian desktop](screenshots/color-names-hu-light-desktop.png),
  [Hungarian mobile](screenshots/color-names-hu-dark-mobile.png).
- Tests used signed local identity fixtures, without live Gateway/production data,
  other browser engines or physical touch hardware. Nothing was published/deployed.

## Board list view — 23 December 2026

- Built and vetted Planner, ran the full and race suites with disposable
  PostgreSQL 17 and headless Brave, and ran the parent localization checks.
- Checked English and Hungarian in light and dark themes at 320, 390, 768 and
  1440 px. Reviewed the rendered list, control alignment and destination menu.
  Browser tests check one card per row, initial view, menu bounds, keyboard
  selection, Escape, combined filters and separate board preferences.
- Exercised failed and successful moves, navigation back to the saved card,
  draft retention across views and creation under both filters. The browser
  fixture uses the real handlers, database and CSP with a test identity.
- See the [mobile list](screenshots/board-dark-mobile.png) and move menus in
  [English](screenshots/list-move-light-mobile.png) and
  [Hungarian](screenshots/list-move-hu-dark-mobile.png).

## Board controls — 24 December 2026

The [light](mockups/task-list.html) and [dark](mockups/dark/task-list.html)
previews share the production toolbar styles. Checked both languages and themes
at 320, 390, 768, 1024, 1200, 1440 and 2560 px in Brave. Verified the view
selector, color swatches, List column filter, rename pen and separate delete
confirmation. Both views keep Delete board directly below the board on the
left, even when the footer sits at the bottom of a tall page.

Production browser tests use signed fixtures, the real handlers and disposable
PostgreSQL. Mockup edits and deletion affect sample data in the current tab.
