# Planner development

Independent Go module `github.com/razzie-cloud/planner`, registered as the parent
`planner/` submodule. Read `docs/reference.md` and `docs/verification.md`.

- PostgreSQL owns user types, boards and cards. Scope every lookup and mutation
  by the verified Gateway UUID, including for admins. Require signed assertions,
  host validation, exact POST Origin, JSON/body bounds and fail-closed key refresh.
- Preserve manual card/column ordering, stable column UUIDs and the board revision.
  Serialize mutation through the scoped row lock. Reordering columns carries their
  cards and open composer; a stale save must keep drafts and require explicit reload.
- Types are creation templates, copied into independent boards. Keep sensible
  built-in defaults and variable ordered columns. No background movement or sorting.
- Embed local PicoCSS/HTMX, the exact shared logo/account header and CommonMark safe
  renderer. Keep app/sidebar swaps, fresh history restoration and draft guards.
  Cards use a colored top border with an attached down-chevron color control and
  an accessible twelve-swatch popover in four columns. Cards and board tiles have
  gold hover/focus outlines and open from their whole surface; preserve nested
  controls and Markdown links. Render card descriptions as safe Markdown.
  Board creation uses a centered dialog; card creation stays inline. Retain one
  detailed card editor and non-drag placement controls. Board deletion requires
  explicit confirmation and the current revision under the same scoped row lock.
- Preserve private readiness, graceful shutdown, bounded discovery and classified
  JSON logs. Do not log request content or raw backend errors. Append migrations.
- Keep design fixtures in `docs/mockups/` separate from real APIs and persistence.
  They use local GET receipts and browser-tab state only. The standalone mockup
  browser check now uses this repository's own `tests/browser` harness.
- Format Go and run build, vet, tests and race tests. Integration needs disposable
  loopback `TEST_DATABASE_URL`; browser tests need `CHROMIUM_EXECUTABLE_PATH`.
  Check both themes/mobile and desktop with production CSP, movement, conflicts,
  ownership, history and draft retention. Only use local/disposable dependencies.
- Parent orchestration stays in the parent; Swarm files stay in `infra`.
  Commit here before updating the parent pin; publish only on an explicit request.
  Do not push, release or deploy without authorization.

## Localization

Every UI change must include English source messages and Hungarian catalog entries,
including accessible labels, configured cards, browser copy and errors. Keep machine
identifiers and user content literal. Catalog files are BCP 47 tags; adding a catalog
registers its language automatically. Keep all catalogs' source keys and placeholders
in sync. Run the module tests (including translation coverage) and the parent's
`make test-localization`; inspect both languages/themes at mobile/tablet/desktop.
