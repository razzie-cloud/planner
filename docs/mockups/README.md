# Planner frontend mockups

Interactive HTML concepts using local PicoCSS, HTMX and the shared Razzie Cloud
brand and account header. All application state is simulated in the browser.

## Small-screen task list

Run `go run scripts/serve.go` from the parent checkout and open
[the preview](http://127.0.0.1:8765/services/planner/docs/mockups/task-list.html).
The [light](task-list.html) and [dark](dark/task-list.html) pages use Planner’s
current stylesheet. Switch between English and Hungarian in the preview bar.
Use **Reset demo** to restore both sample boards in the current tab.

- Use the pen beside the board name to rename it. **Delete board** appears
  directly below the board on the left. Confirming removes that sample board
  from this tab.
- The gold **New card** action sits beside the view selector on desktop.
  **Color filter** opens twelve swatches and **Name colors**. Both views
  share the color selection. Only List shows and applies the column filter.

- On first opening each board, List is selected through 760 px and Columns above it.
  Switch views, visit Weekend trip, then return to Home projects. Each board keeps
  its view and filters for this tab.
- List follows column order and the manual order within each column. Try **To do**
  and **Blue** for two matches, then **Gold** for an empty result. Clear filters
  restores all cards.
- Tap the column name under a title to [move a card](task-list-move-mobile.png)
  ([dark mode](dark/task-list-move-mobile.png)). Select a destination to append the card
  there immediately. A confirmation remains visible if the filters hide it.
  The colored tab opens the twelve swatches. Both menus support arrow keys and Escape.
- Open any card to edit its title, column or color. In List, new cards start with
  the active filters. The compact sample editor uses a local HTMX receipt. Changes stay in
  session storage. This preview omits descriptions and drag controls.

Compare [desktop](task-columns-desktop.png), [dark desktop](dark/task-columns-desktop.png),
[List](task-list-mobile.png), [Columns](task-columns-mobile.png),
[combined filters](dark/task-list-filtered-mobile.png) and
[Hungarian List](dark/task-list-hu-mobile.png).

## Earlier design screens

| Screen | Light | Dark | Screenshots |
| --- | --- | --- | --- |
| Manual board | [Board](index.html) | [Board](dark/index.html) | [Desktop](index-desktop.png), [mobile](index-mobile.png), [dark desktop](dark/index-desktop.png), [dark mobile](dark/index-mobile.png) |
| Board overview | [Boards](boards.html) | [Boards](dark/boards.html) | [Desktop](boards-desktop.png), [mobile](boards-mobile.png), [dark desktop](dark/boards-desktop.png) |
| Board types | [Types](board-types.html) | [Types](dark/board-types.html) | [Desktop](board-types-desktop.png), [mobile](board-types-mobile.png), [dark desktop](dark/board-types-desktop.png) |
| First board | [First use](boards.html?empty=1) | [First use](dark/boards.html?empty=1) | [Desktop](boards-empty-desktop.png), [mobile](boards-empty-mobile.png) |
| Custom type editor | Open **New board type** on Types | Same in dark | [Desktop](type-editor-desktop.png), [mobile](type-editor-mobile.png), [dark desktop](dark/type-editor-desktop.png), [dark mobile](dark/type-editor-mobile.png) |
| Create a board | Open **New board** or a type's **Create board** | Same in dark | [Desktop](new-board-desktop.png), [mobile](new-board-mobile.png), [dark mobile](dark/new-board-mobile.png) |
| Add a card inline | Open **New card** or a column’s **Add card** | Same in dark | [Desktop](new-card-desktop.png), [mobile](new-card-mobile.png), [dark desktop](dark/new-card-desktop.png), [dark mobile](dark/new-card-mobile.png) |
| Place a card | Click a card’s grip, then a destination | Same in dark | [Desktop](move-card-desktop.png), [mobile](move-card-mobile.png), [dark mobile](dark/move-card-mobile.png) |
| Detailed card editor | Open a card title | Same in dark | [Desktop](edit-card-desktop.png), [mobile](edit-card-mobile.png), [dark mobile](dark/edit-card-mobile.png) |
| Color popup | Click a card’s color circle | Same in dark | [Desktop](color-picker-desktop.png), [mobile](color-picker-mobile.png), [dark mobile](dark/color-picker-mobile.png) |

## UX cleanup

- Movement no longer opens a dialog. Cards and columns have one grip for drag
  and drop, or click/tap pickup followed by a **Place here** destination. These
  buttons also work with the keyboard. Escape/Cancel ends pickup without moving.
  The non-drag path follows the [W3C guidance on dragging alternatives](https://www.w3.org/WAI/WCAG22/Understanding/dragging-movements).
- Cards drop the generated IDs, repeated Move links, full color dropdowns and
  colored top borders. A title, short description and color circle carry the
  useful information. One **Add card** action per column replaces the duplicate
  header/footer controls; a title-only inline form keeps quick capture on the board.
- Optional Markdown stays in the inline composer's **Add description** disclosure.
  One detailed editor remains for existing cards; it edits content and color,
  while moving stays on the board.
- Board creation is an inline panel with a type and name. The overview previews
  each column's actual name and card count, plus the total columns/cards.
  One title link opens each board, replacing the duplicated Open board action.
- Column editors use a grip and Remove button in place of multiple arrow buttons.
  Reordering a board column carries its cards and any open composer along with it;
  it does not change the reusable type or other boards.
- Color controls show a single circle. Clicking opens a small anchored popup of
  six circles with a selected checkmark. Names remain in tooltips and accessible
  labels. Arrow keys move between swatches; Enter selects; Escape or clicking
  outside dismisses. Choosing a color closes the popup without another Save step.


## Serve locally

From this repository, run `go run scripts/serve.go` and visit
<http://127.0.0.1:8765/docs/mockups/index.html>. `--addr 127.0.0.1:8767` chooses
another port. The server requires loopback. `file://` cannot load HTMX fixtures.
From the parent, `go run scripts/serve.go` also serves these pages under
`/planner/docs/mockups/`. Stop the server afterward.

## Try the flows

1. Drag cards between columns or before another card to reorder. Drag a column
   by its heading grip to move it together with its cards. Alternatively, click
   a grip and then **Place here**; keyboard users can activate both with Enter.
   These placement controls appear only during pickup. Wide boards scroll inside
   the workspace. Cancel/Escape leaves the order unchanged.
2. Click a color circle to open the six swatches: Slate, Blue, Green, Gold, Rose
   and Violet. The current choice has a checkmark. A selection applies immediately
   after the local fixture receipt; failed requests keep the old color and popup.
3. Use **New card** or a column's **Add card** to open an inline composer. Enter
   a title and press Enter to add it. **Add description** reveals optional Markdown
   and a live preview. New cards start Slate; change the circle on the saved card.
   Open a card title for the detailed Markdown/color editor.
4. Open **Your boards → New board**. The creator opens inline, Kanban preselected.
   Pick a type, enter a name and create it: the empty board opens with its own
   columns. The overview labels each column and shows its current card count.
5. In **Board types**, choose Simple (To do / Doing / Done), Kanban (Backlog /
   To do / In progress / Done), or Weekly plan (Monday–Friday). Define a new type
   using a name, optional Markdown and one or more named columns. Drag the column
   grips to reorder, or click a grip and choose a place. Use **Create board** on
   the saved type to start a board from it.
6. **First use** opens a separate empty sample workspace. Theme links preserve
   the workspace and selected board. Opening another inline composer focuses the
   existing draft instead of discarding it. Cancel/Escape closes the detail editor
   and returns focus. Navigation discards unsaved forms; saved sample state
   survives theme changes and reloads in this tab.

Board types are templates: creating a board copies its ordered column list.
There is no automation, priority sorting or automatic movement. Type editing,
deletion, shared boards and production concurrency are outside this proposal.

## Boundaries and assets

Forms and drag/color actions fetch authored `fragments/updated.html` GET receipts
before changing sample state. `hx-params="none"` keeps all entered values out of
requests. A failed request retains the form draft and old board state; retry
applies the action. No API is called and there are no production writes.

Only `planner-preview-v1` and `planner-preview-v1-empty` in sessionStorage retain
sample state. Storage failure leaves the page usable and explains that state
will reset on navigation. No real account data is read. The account/cloud links
are explicitly invalid sample destinations, and the sample user is a regular
member with no administrator badge.

`assets/` keeps exact local copies of the shared logo, favicon, account-header CSS,
PicoCSS and HTMX with licenses. [CommonMark.js](https://github.com/commonmark/commonmark.js)
0.31.2 is vendored with its license for live Markdown previews, using its documented
`safe` renderer. Raw HTML and dangerous link URLs are removed; images display
their alt text without fetching. Preview headings stay below the page's h1.
The swatch popup uses native HTML popovers and CSS anchor positioning ([browser platform reference](https://developer.mozilla.org/en-US/docs/Web/CSS/Guides/Anchor_positioning/Using)).
There are no external scripts, fonts or runtime image requests. CSP blocks
inline scripts/styles, eval and external connections. HTMX evaluation and history
snapshots are disabled.

## Verification

The browser regression uses Planner's own CDP harness:

```sh
CHROMIUM_EXECUTABLE_PATH=/usr/bin/brave go run tests/mockups.go
```

Run the check inside Planner with its Go dependencies available. The static
mockups and preview server themselves need no modules or installed packages. It starts and closes a disposable
loopback file server and browser. It saves screenshots beside these pages.

The current acceptance record is in the parent
[frontend mockup guide](../../../docs/frontend-mockups.md#planner-board-proposal).
Brave/Chromium passed 32 layouts in both themes at 320/390/768/1440 pixels.
Checks cover inline creation, named column previews, swatch popup positioning and
selection, safe Markdown, keyboard pickup/placement, card and column dragging,
column/card association, draft retention and failed-receipt retry. All 420 requests were local GETs without submitted draft values; forty
screenshots were saved. HTML references, unique
IDs, exact shared assets and whitespace were also checked. Representative light/
dark desktop/mobile screenshots were visually reviewed. Temporary servers and
browsers close after the run. Other browser engines and physical touch devices
have not been exercised.
Production now implements this design separately, with signed Gateway identity
and durable PostgreSQL state. See the [service verification](../verification.md).
These fixtures remain independent examples and make no real backend writes.
