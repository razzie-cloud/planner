# Planner development

Planner is an independent repository, currently containing interactive design
mockups only. App source belongs here; parent orchestration belongs in Razzie
Cloud and production Swarm configuration belongs in `infra`.

- Keep mockups in `docs/mockups/`, independent of production data or APIs.
  Follow the parent frontend-mockup skill and shared Razzie Cloud brand.
- Manual card placement is the primary workflow. Support dragging across and
  within columns; columns move with their cards. Grips support click/tap pickup
  and placement with keyboard equivalents, without a movement dialog.
- A board type has a required name, optional Markdown description and an ordered,
  nonempty list of named columns. Board creation requires only a type and a name.
- Keep card capture and board creation inline. Retain one detailed card editor.
  Color controls use one circle that opens a named, keyboard-accessible swatch popup.
- Cards have a required title, optional Markdown description and a color from
  the named preset palette. Color must not be the only way to identify a card.
- Preserve local drafts on failed fixture requests. Mockup values never leave
  the browser, and all fixture requests are parameter-free local GETs.
- Reuse local PicoCSS/HTMX, exact brand/account-header assets and CommonMark's
  safe renderer. Keep theme counterparts synchronized and check mobile widths.
- See `docs/mockups/README.md` for checks. No service/backend exists yet; do not
  describe the preview as authenticated, durable or deployed.
- Future production work must verify signed Gateway UUIDs, scope PostgreSQL
  records by owner and follow current parent new-app guidance. Do not copy Notes'
  S3 storage or indexing architecture into this app.
- Do not push or deploy without an explicit request.
