# Planner

Manual ticket boards for Razzie Cloud. Pick a board type, name your board, and
start moving cards. This repository currently contains interactive frontend
mockups, contributor guidance and a standalone preview server.

## Preview

```sh
go run scripts/serve.go --addr 127.0.0.1:8765
```

Open <http://127.0.0.1:8765/docs/mockups/index.html>. No database, package install,
frontend build or network assets are needed. Stop the server with Ctrl+C.

- Drag cards or whole columns to change their order. Click/tap a grip and then
  **Place here** to move without dragging; the same controls work with a keyboard.
- Choose **Simple**, **Kanban**, or **Weekly plan**, or define a type with your
  own named columns and an optional Markdown description.
- Create a board using just its type and name. Column order is copied from the
  type; each board has its own cards and manual order.
- Add cards inline from the board toolbar or a column, with an optional Markdown
  description. Card titles open the detailed editor. Each card’s color circle
  opens six swatches in a small popup; selection applies immediately.
- Use light/dark mode or **First use** to review the empty-board experience.

Changes are sample state in this browser tab's sessionStorage. Closing the tab
clears them; **Reset demo** resets the current sample workspace. First use has
its own sample workspace. Fixture requests are local GETs without entered values.

See the [screen guide and screenshots](docs/mockups/README.md) and
[contributor instructions](AGENTS.md). Authentication, PostgreSQL persistence,
production Go handlers, images and Compose/Swarm integration are future work.

## Repository status

`planner/` is a Git submodule of the Razzie Cloud parent repository, on `master`
with origin `git@github.com:razzie-cloud/planner.git`. The reviewed mockups and
browser checks are recorded in its local initial commit.

The SSH remote was reachable and empty when registered. This local commit has
not been pushed. Publish it only on an explicit request, before publishing any
parent commit that references it; a fresh recursive clone needs that commit to
be available remotely. Source files are tracked only in Planner; the parent
tracks `.gitmodules` and the Planner gitlink.
