/* Embedded Planner UI. PostgreSQL owns state; requests carry board revisions. */
(() => {
  "use strict";
  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
  const escape = value => String(value).replace(/[&<>"']/g, c => ({"&":"&amp;", "<":"&lt;", ">":"&gt;", '"':"&quot;", "'":"&#39;"}[c]));
  const colors = ["Slate", "Blue", "Green", "Gold", "Rose", "Violet", "Teal", "Cyan", "Lime", "Orange", "Red", "Pink"];
  const parser = new commonmark.Parser();
  const writer = new commonmark.HtmlRenderer({safe: true});
  let state, board, screen, messages = {};
  let listView, filterColumn, filterColor;
  function readView() {
    let saved;
    try { saved = JSON.parse(sessionStorage.getItem("planner.view." + board.id)); } catch {}
    listView = typeof saved?.list === "boolean" ? saved.list : matchMedia("(max-width:760px)").matches;
    filterColumn = board.column_ids.includes(saved?.column) ? saved.column : "";
    filterColor = colors.includes(saved?.color) ? saved.color : "";
  }
  function updateView() {
    picked = null;
    try {
      sessionStorage.setItem("planner.view." + board.id, JSON.stringify({list:listView, column:filterColumn, color:filterColor}));
    } catch { /* Storage may be disabled. Keep the current view usable. */ }
    renderBoard();
  }
  const t = (source, values = {}) => (messages[source] || source).replace(/\{(\w+)\}/g, (match, key) => Object.hasOwn(values, key) ? String(values[key]) : match);
  const h = (source, values) => escape(t(source, values));
  const count = (n, one, many) => t(n === 1 ? one : many, {count:n});
  // Only built-in copies carry this marker; custom and historical saved text stays literal.
  const boardType = b => b.builtin_type ? t(b.type) : b.type;
  const columnName = (b, i) => b.builtin_type ? t(b.columns[i]) : b.columns[i];
  const displayType = type => type.builtin ? {...type, name:t(type.name), description:t(type.description), columns:type.columns.map(c => t(c))} : type;
  let busy = false;
  let dirtyForms = new Set();
  function readState() {
    state = JSON.parse($("#planner-state").dataset.state);
    messages = JSON.parse($("#planner-state").dataset.messages);
    document.documentElement.lang = $("#planner-state").dataset.language;
    board = state.board;
    screen = state.screen;
    editingCard = null; picked = null; composer = null; pendingDrag = null; pendingColor = null;
    dirtyForms.clear();
    if (board) readView();
    colorSource = null; dragging = null; beforeDrop = null;
    document.title = (board?.name || (screen === "types" ? t("Board types") : t("Your boards"))) + " · " + t("Planner") + " · Razzie Cloud";
    if (screen === "types") resetType();
    render();
    document.body.dataset.ready = "true";
  }
  let editingCard = null;
  let dragging = null;
  let pendingDrag = null;
  let pendingColor = null;
  let beforeDrop = null;
  let picked = null;
  let colorSource = null;
  let composer = null;
  function notice(message) { $("#feedback").textContent = message; }
  function nextID() { return crypto.randomUUID(); }
  function pageURL(file, id) {
    if (file === "board-types.html") return "/types";
    if (file === "index.html") return "/boards/" + (id || board.id);
    return "/boards";
  }
  async function mutate(url, input) {
    if (busy) throw new Error(t("Wait for the current change to finish."));
    busy = true;
    try {
      const response = await fetch(url, {method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify(input)});
      let value;
      try { value = await response.json(); } catch (_) { throw new Error(t("Planner could not save this change. Your draft is kept; try again.")); }
      if (!response.ok) {
        if (response.status === 409) $("#reload-current").hidden = false;
        throw new Error(value.error || t("Planner could not save this change. Your draft is kept; try again."));
      }
      if (board && value.id === board.id && value.revision > board.revision) {
        const link = $(`.board-links a[href="/boards/${board.id}"]`);
        if (link) link.parentElement.parentElement.prepend(link.parentElement);
      }
      return value;
    } catch (error) {
      if (error instanceof TypeError) throw new Error(t("Planner could not be reached. Your draft is kept; try again."));
      throw error;
    } finally { busy = false; }
  }
  async function reloadBoard() {
    if (busy) return;
    busy = true;
    try {
      const response = await fetch("/api/boards/" + board.id);
      if (!response.ok) throw new Error(t("Could not reload this board. Your draft is kept."));
      const current = await response.json();
      const columnID = composer !== null ? board.column_ids[composer] : null;
      board = current; state.board = board;
      if (columnID) composer = board.column_ids.indexOf(columnID);
      picked = null;
      if (editingCard) {
        editingCard = board.cards.find(c => c.id === editingCard.id);
        $("#save-card").disabled = $("#delete-card").disabled = !editingCard;
        if (!editingCard) $("#card-feedback").textContent = t("This card was deleted. Your draft is kept for copying.");
      }
      if ($("#color-picker")?.matches(":popover-open")) $("#color-picker").hidePopover();
      renderBoard(); $("#reload-current").hidden = true;
      notice(t("Board reloaded. Your draft is kept; review the board and retry your change."));
    } catch (error) { notice(error.message); }
    finally { busy = false; }
  }
  function navigate(url) { return htmx.ajax("GET", url, {target:"#planner-app", swap:"outerHTML"}); }
  function markdown(value) {
    const template = document.createElement("template");
    template.innerHTML = writer.render(parser.parse(value));
    // Keep previews local: Markdown images are shown as alt text without fetching.
    $$("img", template.content).forEach(img => img.replaceWith(document.createTextNode(t("[Image: {alt}]", {alt:img.alt || t("image")}))));
    $$("h1,h2", template.content).forEach(heading => {
      const replacement = document.createElement("h3");
      replacement.append(...heading.childNodes);
      heading.replaceWith(replacement);
    });
    return template.innerHTML;
  }
  function refreshPreview(input) {
    $("#" + input.dataset.preview).innerHTML = input.value.trim() ? markdown(input.value) : `<p class="muted">${h("Nothing to preview yet.")}</p>`;
  }
  function colorTrigger(color, id, label) {
    return `<button type="button" class="color-trigger tone-${color.toLowerCase()}" data-color="${id}" aria-label="${h("Color for {title}: {color}", {title:label, color:colorLabel(color)})}" title="${h("{color}; change color", {color:colorLabel(color)})}" aria-controls="color-picker" aria-expanded="false"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg></button>`;
  }
  function colorLabel(color) {
    const name = board?.color_names?.[color];
    return name ? t("{color}: {name}", {color:t(color), name}) : t(color);
  }
  const grip = '<svg width="14" height="18" viewBox="0 0 14 18" fill="currentColor" aria-hidden="true"><circle cx="4" cy="4" r="1.2"/><circle cx="10" cy="4" r="1.2"/><circle cx="4" cy="9" r="1.2"/><circle cx="10" cy="9" r="1.2"/><circle cx="4" cy="14" r="1.2"/><circle cx="10" cy="14" r="1.2"/></svg>';
  function placeCard(column, before = "end", title = t("Place here")) {
    return picked?.kind === "card" ? `<button type="button" class="place-card" data-place-card="${column}" data-before="${before}" aria-label="${escape(title)}">${h("Place here")}</button>` : "";
  }
  function columnOptions() {
    return board.column_ids.map((id, i) => `<option value="${id}">${escape(columnName(board,i))}</option>`).join("");
  }
  function renderTicket(card, i, name) {
    const handle = listView ? "" : `<button type="button" class="drag-handle" data-pick-card="${card.id}" aria-label="${h("Move {title}", {title:card.title})}" aria-pressed="${picked?.kind === "card" && picked.id === card.id}" title="${h("Drag card, or click to place")}">${grip}</button>`;
    const move = listView ? `<button type="button" class="move-task" data-move="${card.id}" popovertarget="move-picker" aria-label="${h("Move {title}, current column: {column}", {title:card.title, column:name})}"><span>${escape(name)}</span><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg></button>` : "";
    return `${placeCard(i, card.id, t("Place before {title}", {title:card.title}))}<article class="ticket tone-${card.color.toLowerCase()}${picked?.kind === "card" && picked.id === card.id ? " picked" : ""}" draggable="${!listView}" data-card="${card.id}" aria-label="${escape(card.title)}"><div class="ticket-top">${handle}<button type="button" class="ticket-title" data-edit="${card.id}">${escape(card.title)}</button>${colorTrigger(card.color, card.id, card.title)}</div>${card.description ? `<div class="ticket-summary markdown">${markdown(card.description)}</div>` : ""}${move}</article>`;
  }
  function renderBoard() {
    if (!board) {
      $("#board-heading").textContent = t("Your first board awaits");
      $("#new-card").hidden = true;
      $("#board-scroll").innerHTML = `<article class="empty-state"><h2>${h("Make room for a plan.")}</h2><a role="button" href="${pageURL("boards.html")}">${h("Create a board")}</a></article>`;
      $("#board-total").textContent = t("0 cards");
      return;
    }
    $("#board-heading").textContent = board.name;
    const boardLink = $(`.board-links a[href="/boards/${board.id}"]`);
    if (boardLink) boardLink.textContent = board.name;
    $("#board-kind").textContent = boardType(board);
    document.title = board.name + " · " + t("Planner") + " · Razzie Cloud";
    if ($("#move-picker").matches(":popover-open")) $("#move-picker").hidePopover();
    if (!board.column_ids.includes(filterColumn)) filterColumn = "";
    const activeColumn = listView ? filterColumn : "";
    const visible = board.cards.filter(card => (!filterColor || card.color === filterColor) &&
      (!activeColumn || board.column_ids[card.column] === activeColumn));
    const filtered = !!(filterColor || activeColumn);
    $("#main").toggleAttribute("data-list-view", listView);
    $("#board-scroll").setAttribute("aria-label", listView ? t("Task list") : t("Board columns; scroll horizontally to see more"));
    $$("[data-view]").forEach(button => button.setAttribute("aria-pressed", (button.dataset.view === "list") === listView));
    $("#filter-column").hidden = !listView;
    $("#filter-column").innerHTML = `<option value="">${h("All columns")}</option>` + columnOptions();
    $("#filter-column").value = filterColumn;
    $("#drag-guide").hidden = listView;
    $("#clear-filters").hidden = !filtered;
    $("#board-total").textContent = filtered ? t("{visible} of {total} cards", {visible:visible.length, total:board.cards.length}) : count(board.cards.length, "{count} card", "{count} cards");
    const filter = $("#filter-board");
    const swatches = filterColor ? [filterColor] : ["Blue", "Gold", "Rose"];
    filter.innerHTML = swatches.map(color => `<span class="color-dot tone-${color.toLowerCase()}" aria-hidden="true"></span>`).join("") + h(filterColor || "Color filter");
    if (filterColor) filter.setAttribute("aria-label", t("Filter by color: {color}", {color:colorLabel(filterColor)}));
    else filter.removeAttribute("aria-label");
    filter.title = filterColor ? colorLabel(filterColor) : t("Filter by color");
    const placeColumn = i => picked?.kind === "column" ? `<button type="button" class="place-column" data-place-column="${i}" aria-label="${i < board.columns.length ? h("Place column before {name}", {name:columnName(board,i)}) : h("Place column at the end")}">${h("Place here")}</button>` : "";
    if (composer !== null) $("#planner-app").append($("#quick-card"));
    $("#board").innerHTML = board.columns.map((_, i) => {
      const name = columnName(board, i);
      const cards = visible.filter(card => card.column === i);
      const tickets = cards.map(card => renderTicket(card, i, name)).join("");
      if (listView) return tickets;
      return `${placeColumn(i)}<section class="column${picked?.kind === "column" && picked.index === i ? " picked" : ""}" data-column="${i}" aria-labelledby="column-${i}"><div class="column-head"><button type="button" class="drag-handle" draggable="true" data-pick-column="${i}" aria-label="${h("Move column {name}", {name})}" aria-pressed="${picked?.kind === "column" && picked.index === i}" title="${h("Drag column, or click to place")}">${grip}</button><h2 id="column-${i}">${escape(name)}</h2><span class="column-count">${cards.length}</span></div><div class="card-list">${tickets}${placeCard(i, "end", t("Place at the end of {name}", {name}))}</div><button type="button" class="column-add" data-add="${i}">${h("+ Add card")}</button></section>`;
    }).join("") + placeColumn(board.columns.length);
    if (listView && filtered && !visible.length) $("#board").innerHTML = `<p class="muted">${h("No matching cards")}</p>`;
    $("#placement-status").hidden = !picked;
    if (picked) {
      const title = picked.kind === "card" ? board.cards.find(c => c.id === picked.id).title : columnName(board,picked.index);
      $("#placement-copy").textContent = t("Moving “{title}”. Choose a place on the board.", {title});
    }
    if (composer !== null) mountComposer();
  }
  function renderBoards() {
    $("#boards-empty").hidden = state.boards.length > 0;
    $("#boards-list").innerHTML = state.boards.map(b => `<article class="board-tile" data-board="${b.id}" data-pinned="${b.pinned}"><div class="board-tile-top"><span class="eyebrow">${escape(boardType(b))}</span><button type="button" class="pin-toggle secondary outline" data-pin="${b.id}" aria-pressed="${b.pinned}" aria-label="${h(b.pinned ? "Unpin {name}" : "Pin {name}", {name:b.name})}" title="${h(b.pinned ? "Unpin board" : "Pin board")}"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m16 3 5 5-4 1-3 5-1 4-7-7 4-1 5-3 1-4ZM9 15l-6 6"/></svg></button></div><h2><a href="${pageURL("index.html", b.id)}" hx-get="${pageURL("index.html", b.id)}" hx-target="#planner-app" hx-swap="outerHTML">${escape(b.name)}</a></h2><ol class="mini-columns" aria-label="${h("Columns in order")}">${b.columns.map((name, i) => `<li><span>${escape(columnName(b,i))}</span><span class="color-counts">${colors.map(color => { const count = b.cards.filter(c => c.column === i && c.color === color).length; return count ? `<span class="color-count tone-${color.toLowerCase()}" aria-label="${h(count === 1 ? "{count} {color} card" : "{count} {color} cards", {count, color:t(color)})}" title="${h("{color}: {count}", {color:t(color), count})}">${count}</span>` : ""; }).join("") || '<small>0</small>'}</span></li>`).join("")}</ol><small>${escape(count(b.cards.length, "{count} card", "{count} cards"))} · ${escape(count(b.columns.length, "{count} column", "{count} columns"))}</small></article>`).join("");
  }
  function renderTypes() {
    $("#types-list").innerHTML = state.types.map(displayType).map(type => `<article class="type-card"><div class="section-heading"><h2>${escape(type.name)}</h2><span class="badge">${h(type.builtin ? "Starter" : "Custom")}</span></div>${type.description ? `<div class="markdown">${markdown(type.description)}</div>` : `<p class="hint">${h("No description")}</p>`}<ol class="column-chips" aria-label="${h("Columns in order")}">${type.columns.map(c => `<li>${escape(c)}</li>`).join("")}</ol><button type="button" class="secondary outline" data-use-type="${escape(type.id)}">${h("Create board")}</button></article>`).join("");
  }
  function render() {
    if (screen === "board") renderBoard();
    if (screen === "boards") renderBoards();
    if (screen === "types") renderTypes();
    htmx.process($("#planner-app"));
    if (screen === "boards") {
      const more = document.createElement("nav"); more.className = "inline"; more.setAttribute("aria-label", t("Board pages"));
      if (state.page > 0) more.innerHTML += `<a href="/boards?page=${state.page-1}" hx-get="/boards?page=${state.page-1}" hx-target="#planner-app" hx-swap="outerHTML">${h("← Previous")}</a>`;
      if (state.more) more.innerHTML += `<a href="/boards?page=${state.page+1}" hx-get="/boards?page=${state.page+1}" hx-target="#planner-app" hx-swap="outerHTML">${h("More boards →")}</a>`;
      $("#boards-content").after(more); htmx.process(more);
    }
  }
  let opener;
  function openDialog(id, trigger) {
    opener = trigger || document.activeElement;
    opener?.focus({preventScroll:true});
    const dialog = $(id);
    $$(".form-feedback", dialog).forEach(el => { el.textContent = ""; });
    dialog.showModal();
  }
  document.addEventListener("close", event => {
    const dialog = event.target;
    if (!dialog.matches?.("dialog")) return;
    const form = $("form", dialog);
    if (form) dirtyForms.delete(form.id);
    if (document.activeElement !== document.body && !dialog.contains(document.activeElement)) return;
    if (opener?.isConnected) opener.focus(); else $("#main").focus();
  }, true);
  function openBoard(typeID, trigger) {
    if ($("#board-create").open) { $("#board-name").focus(); return; }
    $("#board-form").reset();
    delete $("#board-form").dataset.requestID;
    $("#board-type").innerHTML = state.types.map(displayType).map(type => `<option value="${escape(type.id)}">${escape(type.name)} · ${escape(count(type.columns.length, "{count} column", "{count} columns"))}</option>`).join("");
    $("#board-type").value = typeID || "kanban";
    previewType();
    openDialog("#board-create", trigger);
    $("#board-name").focus();
  }
  function previewType() {
    const type = displayType(state.types.find(t => t.id === $("#board-type").value));
    $("#board-type-preview").innerHTML = `<div class="markdown">${markdown(type.description)}</div><ol class="column-chips" aria-label="${h("Starting columns")}">${type.columns.map(c => `<li>${escape(c)}</li>`).join("")}</ol>`;
  }
  function openCard(id, trigger) {
    editingCard = id ? board.cards.find(c => c.id === id) : null;
    $("#card-form").reset();
    $("#save-card").disabled = $("#delete-card").disabled = false;
    $("[data-reload-board]", $("#card-form")).hidden = true;
    $("#card-dialog-title").textContent = t("Edit card");
    $("#save-card").textContent = t("Save changes");
    $("#card-context").textContent = board.name;
    $("#card-title").value = editingCard?.title || "";
    $("#card-description").value = editingCard?.description || "";
    refreshPreview($("#card-description"));
    $("#editor-color").innerHTML = colorTrigger(editingCard.color, "editor", editingCard.title);
    $("#card-form").dataset.color = editingCard.color;
    openDialog("#card-dialog", trigger);
    $("#card-title").focus();
  }
  function mountComposer() {
    const column = $(`[data-column="${composer}"]`);
    $("#quick-target").hidden = !!column;
    if (column) {
      $(".column-add", column).hidden = true;
      column.append($("#quick-card"));
    } else {
      $("#quick-column").innerHTML = columnOptions();
      $("#quick-column").value = board.column_ids[composer];
      $("#board-scroll").before($("#quick-card"));
    }
    $("#quick-card").hidden = false;
  }
  function openComposer(column) {
    if (composer !== null) {
      $("#quick-title").focus();
      return;
    }
    composer = column;
    $("#quick-form").reset();
    $("#quick-form").dataset.color = (listView && filterColor) || "Slate";
    delete $("#quick-form").dataset.requestID;
    $("#quick-feedback").textContent = "";
    refreshPreview($("#quick-description"));
    mountComposer();
    $("#quick-title").focus();
  }
  function closeComposer() {
    const column = composer;
    $("#planner-app").append($("#quick-card"));
    $("#quick-card").hidden = true;
    composer = null;
    dirtyForms.delete("quick-form");
    renderBoard();
    ($(`[data-add="${column}"]`) || $("#new-card")).focus();
  }
  function clearPick() {
    const previous = picked;
    picked = null;
    renderBoard();
    if (previous) $(previous.kind === "card" ? `[data-pick-card="${previous.id}"]` : `[data-pick-column="${previous.index}"]`)?.focus({preventScroll:true});
  }
  async function requestMove(move) {
    if (pendingDrag || busy) return;
    pendingDrag = move;
    const payload = {kind:move.kind === "card" ? "move_card" : "move_column", revision:board.revision,
      id:move.id || "", column_id:board.column_ids[move.kind === "card" ? move.column : move.index],
      before:move.kind === "card" ? (move.before === "end" ? "" : move.before) : (board.column_ids[move.before] || "")};
    const composerID = composer !== null ? board.column_ids[composer] : null;
    const movedColumnID = payload.column_id;
    try {
      board = await mutate("/api/boards/" + board.id, payload); state.board = board;
      if (composerID) composer = board.column_ids.indexOf(composerID);
      picked = null; renderBoard();
      if (move.fromList && listView) {
        const card = board.cards.find(c => c.id === move.id);
        ($(`[data-move="${card.id}"]`) || $("#clear-filters")).focus();
        notice(t("Moved “{title}” to “{column}”.", {title:card.title, column:columnName(board,card.column)}));
      } else {
        $(move.kind === "card" ? `[data-pick-card="${move.id}"]` : `[data-pick-column="${board.column_ids.indexOf(movedColumnID)}"]`)?.focus({preventScroll:true});
        notice(t("Moved."));
      }
    } catch (error) { notice(error.message); }
    finally { pendingDrag = null; }
  }
  function openColor(button) {
    const picker = $("#color-picker");
    const same = colorSource === button && picker.matches(":popover-open");
    if (picker.matches(":popover-open")) picker.hidePopover();
    if (same) return;
    (button.closest("dialog") || $("#planner-app")).append(picker);
    colorSource = button;
    const filtering = button.id === "filter-board";
    picker.setAttribute("aria-label", t(filtering ? "Filter by color" : "Card color"));
    const current = filtering ? filterColor : button.dataset.color === "editor" ? $("#card-form").dataset.color : board.cards.find(c => c.id === button.dataset.color).color;
    picker.innerHTML = colors.map(color => `<button type="button" class="color-swatch tone-${color.toLowerCase()}" data-swatch="${color}" title="${escape(colorLabel(color))}" aria-label="${escape(colorLabel(color))}" aria-pressed="${color === current}"><span class="color-dot" aria-hidden="true"></span></button>`).join("");
    if (filtering) picker.insertAdjacentHTML("beforeend", `<button type="button" class="all-colors secondary outline" data-clear-filter aria-pressed="${!filterColor}">${h("All colors")}</button><button type="button" class="name-colors secondary outline" id="name-colors">${h("Name colors")}</button>`);
    button.classList.add("picker-anchor");
    button.setAttribute("aria-expanded", "true");
    button.focus({preventScroll:true});
    picker.showPopover({source:button});
    $('[aria-pressed="true"]', picker).focus({preventScroll:true});
  }
  document.addEventListener("toggle", event => {
    if (event.target.id !== "color-picker") return;
    if (event.newState === "closed") {
      $$(".picker-anchor").forEach(button => { button.classList.remove("picker-anchor"); button.setAttribute("aria-expanded", "false"); });
    }
  }, true);
  function columnRow(value = "") {
    const row = document.createElement("div");
    row.className = "column-row";
    row.innerHTML = `<button type="button" class="drag-handle" draggable="true" data-pick-type title="${h("Drag column, or click to place")}">${grip}</button><input required maxlength="80" value="${escape(value)}" aria-describedby="columns-help"><button type="button" class="remove-column" data-column-remove>×</button>`;
    $("#column-editor").append(row);
    labelColumns();
    return row;
  }
  function labelColumns() {
    const rows = $$(".column-row");
    $$(".place-type").forEach(button => button.remove());
    rows.forEach((row, i) => {
      $("input", row).setAttribute("aria-label", t("Column {number} name", {number:i+1}));
      $("[data-pick-type]", row).setAttribute("aria-label", t("Move column {number}", {number:i+1}));
      $("[data-pick-type]", row).setAttribute("aria-pressed", String(row.classList.contains("picked")));
      $("[data-column-remove]", row).setAttribute("aria-label", t("Remove column {number}", {number:i+1}));
      $("[data-column-remove]", row).disabled = rows.length === 1;
    });
    if ($(".column-row.picked")) {
      rows.forEach((row, i) => row.insertAdjacentHTML("beforebegin", `<button type="button" class="place-type" data-place-type="${i}">${h("Place here")}</button>`));
      $("#column-editor").insertAdjacentHTML("beforeend", `<button type="button" class="place-type" data-place-type="${rows.length}">${h("Place at the end")}</button>`);
    }
  }
  function resetType() {
    delete $("#type-form").dataset.requestID;
    $("#type-form").reset();
    $("#column-editor").replaceChildren();
    ["To do", "Doing", "Done"].map(c => t(c)).forEach(columnRow);
    refreshPreview($("#type-description"));
    $("#type-feedback").textContent = "";
  }

  document.addEventListener("click", async event => {
    const button = event.target.closest("button");
    if (!button) {
      const ticket = event.target.closest(".ticket");
      if (ticket && !event.target.closest("a,input,textarea,select,summary") && !window.getSelection()?.toString()) openCard(ticket.dataset.card, $("[data-edit]", ticket));
      return;
    }
    if (button.dataset.view) {
      listView = button.dataset.view === "list";
      updateView();
    }
    if (button.id === "clear-filters") {
      if (listView) filterColumn = "";
      filterColor = "";
      updateView();
      $(listView ? "#filter-column" : "#filter-board").focus();
    }
    if (button.dataset.move) {
      const card = board.cards.find(c => c.id === button.dataset.move);
      $("#move-picker").innerHTML = `<strong>${h("Move to")}</strong>` + board.columns.map((_, i) =>
        `<button type="button" data-destination="${i}" data-task="${card.id}" aria-pressed="${card.column === i}" ${card.column === i ? "autofocus" : ""}>${escape(columnName(board,i))}</button>`).join("");
    }
    if (button.hasAttribute("data-destination")) {
      $("#move-picker").hidePopover();
      if (button.getAttribute("aria-pressed") !== "true") {
        requestMove({kind:"card", id:button.dataset.task, column:Number(button.dataset.destination), before:"end", fromList:true});
      }
    }
    if (button.id === "name-colors") {
      $("#color-picker").hidePopover();
      $("#color-name-fields").innerHTML = colors.map(color => `<div class="color-name-row"><label for="color-name-${color}"><span class="color-dot tone-${color.toLowerCase()}" aria-hidden="true"></span>${h(color)}</label><input id="color-name-${color}" data-color-name="${color}" maxlength="80" value="${escape(board.color_names?.[color] || "")}" aria-describedby="color-names-help" autocomplete="off"></div>`).join("");
      $("[data-reload-board]", $("#color-names-form")).hidden = true;
      openDialog("#color-names-dialog", $("#filter-board"));
      $("[data-color-name]").focus();
    }
    if (button.hasAttribute("data-close")) button.closest("dialog").close();
    if (button.id === "reload-current" || button.hasAttribute("data-reload-board")) {
      if (!board) { navigate(location.pathname + location.search); return; }
      await reloadBoard();
      if ($("#reload-current").hidden) $$("[data-reload-board]").forEach(el => { el.hidden = true; });
    }
    if (button.id === "rename-board") {
      $("#rename-form").reset();
      $("#rename-name").value = board.name;
      $("[data-reload-board]", $("#rename-form")).hidden = true;
      openDialog("#rename-dialog", button);
      $("#rename-name").focus();
    }
    if (button.id === "delete-card") {
      if (busy || !editingCard || !window.confirm(t("Permanently delete “{title}”?", {title:editingCard.title}))) return;
      button.disabled = true;
      try {
        board = await mutate("/api/boards/" + board.id, {kind:"delete_card", revision:board.revision, id:editingCard.id});
        state.board = board;
        picked = null;
        renderBoard();
        dirtyForms.delete("card-form");
        $("#card-dialog").close();
        $("#new-card").focus();
        notice(t("Card deleted."));
      } catch (error) {
        $("#card-feedback").textContent = error.message;
        $("[data-reload-board]", $("#card-form")).hidden = $("#reload-current").hidden;
      } finally { button.disabled = false; }
    }
    if (button.hasAttribute("data-close-board")) $("#board-create").close();
    if (button.id === "delete-board") {
      $("#delete-summary").textContent = t(board.cards.length === 1 ? "Delete “{name}” and its {count} card?" : "Delete “{name}” and its {count} cards?", {name:board.name, count:board.cards.length});
      $("#delete-reload").hidden = true;
      openDialog("#delete-dialog", button);
    }
    if (button.id === "delete-reload") {
      await reloadBoard();
      $("#delete-dialog").close();
    }
    if (button.id === "confirm-delete") {
      button.disabled = true;
      try {
        const result = await mutate("/api/boards/" + board.id + "/delete", {revision:board.revision});
        dirtyForms.clear();
        $("#delete-dialog").close();
        navigate(result.url);
      } catch (error) {
        $("#delete-feedback").textContent = error.message;
        $("#delete-reload").hidden = $("#reload-current").hidden;
      } finally { button.disabled = false; }
    }
    if (button.hasAttribute("data-pin")) {
      const target = state.boards.find(b => b.id === button.dataset.pin);
      button.disabled = true;
      try {
        await mutate("/api/boards/" + target.id, {kind:"pin_board", revision:target.revision, pinned:!target.pinned});
        await navigate(location.pathname + location.search);
        $(`[data-pin="${target.id}"]`)?.focus({preventScroll:true});
      } catch (error) { notice(error.message); }
      finally { if (button.isConnected) button.disabled = false; }
    }
    if (button.hasAttribute("data-color") || button.id === "filter-board") openColor(button);
    if (button.hasAttribute("data-swatch") || button.hasAttribute("data-clear-filter")) {
      if (pendingColor) return;
      const color = button.dataset.swatch || "";
      if (colorSource.id === "filter-board") {
        filterColor = color;
        $("#color-picker").hidePopover();
        updateView();
        colorSource.focus({preventScroll:true});
      } else if (colorSource.dataset.color === "editor") {
        $("#card-form").dataset.color = color;
        dirtyForms.add("card-form");
        colorSource.className = "color-trigger tone-" + color.toLowerCase();
        colorSource.setAttribute("aria-label", t("Card color: {color}", {color:colorLabel(color)}));
        colorSource.title = t("{color}; change color", {color:colorLabel(color)});
        $("#color-picker").hidePopover(); colorSource.focus();
      } else {
        pendingColor = {id:colorSource.dataset.color, color};
        try {
          const composerID = composer !== null ? board.column_ids[composer] : null;
          board = await mutate("/api/boards/" + board.id, {kind:"color", revision:board.revision, id:pendingColor.id, color}); state.board = board;
          if (composerID) composer = board.column_ids.indexOf(composerID);
          $("#color-picker").hidePopover(); renderBoard();
          $(`[data-color="${pendingColor.id}"]`)?.focus({preventScroll:true}); notice(t("Color saved."));
        } catch (error) { notice(error.message); }
        finally { pendingColor = null; }
      }
    }
    if (button.hasAttribute("data-pick-card") || button.hasAttribute("data-pick-column")) {
      const next = button.hasAttribute("data-pick-card") ? {kind:"card", id:button.dataset.pickCard} : {kind:"column", index:Number(button.dataset.pickColumn)};
      if (JSON.stringify(next) === JSON.stringify(picked)) clearPick();
      else { picked = next; renderBoard(); $(next.kind === "card" ? `[data-pick-card="${next.id}"]` : `[data-pick-column="${next.index}"]`).focus({preventScroll:true}); }
    }
    if (button.id === "cancel-placement") clearPick();
    if (button.hasAttribute("data-place-card")) requestMove({kind:"card", id:picked.id, column:Number(button.dataset.placeCard), before:button.dataset.before});
    if (button.hasAttribute("data-place-column")) requestMove({kind:"column", index:picked.index, before:Number(button.dataset.placeColumn)});
    if (button.hasAttribute("data-cancel-quick")) closeComposer();
    if (button.id === "new-board" || button.hasAttribute("data-create-board")) openBoard(null, button);
    if (button.hasAttribute("data-use-type")) openBoard(button.dataset.useType, button);
    if (button.id === "new-card") openComposer(listView && filterColumn ? board.column_ids.indexOf(filterColumn) : 0);
    if (button.hasAttribute("data-add")) openComposer(Number(button.dataset.add));
    if (button.hasAttribute("data-edit")) openCard(button.dataset.edit, button);
    if (button.id === "add-column") { dirtyForms.add("type-form"); const row = columnRow(); $("input", row).focus(); }
    if (button.id === "new-type") $("#type-name").focus();
    if (button.id === "reset-type") { dirtyForms.delete("type-form"); resetType(); $("#type-name").focus(); }
    const row = button.closest(".column-row");
    if (row && button.hasAttribute("data-pick-type")) {
      const wasPicked = row.classList.contains("picked");
      $$(".column-row.picked").forEach(el => el.classList.remove("picked"));
      if (!wasPicked) row.classList.add("picked");
      labelColumns();
      button.focus();
    }
    if (row && button.hasAttribute("data-column-remove")) {
      dirtyForms.add("type-form");
      const next = row.nextElementSibling?.closest(".column-row") || row.previousElementSibling?.closest(".column-row");
      row.remove(); labelColumns();
      $("input", next || $(".column-row")).focus();
    }
    if (button.hasAttribute("data-place-type")) {
      dirtyForms.add("type-form");
      const rows = $$(".column-row");
      const moving = $(".column-row.picked");
      const target = rows[Number(button.dataset.placeType)];
      if (target) target.before(moving); else $("#column-editor").append(moving);
      moving.classList.remove("picked"); labelColumns(); $("[data-pick-type]", moving).focus();
    }
  });
  document.addEventListener("keydown", event => {
    if (event.key === "Escape" && !$("dialog[open]") && !$("#color-picker")?.matches(":popover-open")) {
      if (picked) clearPick();
      const row = $(".column-row.picked");
      row?.classList.remove("picked");
      if (screen === "types") labelColumns();
      if (row) $("[data-pick-type]", row).focus();
    }
    if (event.target.hasAttribute("data-destination") && ["ArrowUp", "ArrowDown"].includes(event.key)) {
      event.preventDefault();
      const options = $$("[data-destination]");
      const delta = event.key === "ArrowUp" ? -1 : 1;
      options[(options.indexOf(event.target) + delta + options.length) % options.length].focus();
    }
    if (event.target.hasAttribute("data-swatch") && ["ArrowRight", "ArrowDown", "ArrowLeft", "ArrowUp"].includes(event.key)) {
      event.preventDefault();
      const swatches = $$("[data-swatch]");
      const delta = {ArrowRight:1, ArrowLeft:-1, ArrowDown:4, ArrowUp:-4}[event.key];
      swatches[(swatches.indexOf(event.target) + delta + swatches.length) % swatches.length].focus();
    }
  });
  document.addEventListener("input", event => {
    if (event.target.dataset.preview) refreshPreview(event.target);
    event.target.setCustomValidity?.("");
    const form = event.target.closest("form"); if (form) dirtyForms.add(form.id);
  });
  document.addEventListener("change", event => {
    if (event.target.id === "filter-column") {
      filterColumn = event.target.value;
      updateView();
    }
    if (event.target.id === "quick-column") composer = board.column_ids.indexOf(event.target.value);
    if (event.target.id === "board-type") previewType();
  });
  document.addEventListener("submit", async event => {
    const form = event.target;
    if (!form.matches("[data-planner-form]")) return;
    event.preventDefault();
    for (const input of $$("input[required]", form)) input.setCustomValidity(input.value.trim() ? "" : t("Please enter a name or title."));
    if (!form.reportValidity() || busy) return;
    const feedback = $(".form-feedback", form);
    feedback.textContent = t("Saving…");
    const submit = $('[type="submit"]', form); submit.disabled = true;
    const requestID = form.dataset.requestID || nextID(); form.dataset.requestID = requestID;
    try {
      if (form.id === "color-names-form") {
        const names = Object.fromEntries($$("[data-color-name]", form).map(input => [input.dataset.colorName, input.value.trim()]));
        board = await mutate("/api/boards/" + board.id, {kind:"color_names", revision:board.revision, color_names:names});
        state.board = board;
        renderBoard();
        $("#color-names-dialog").close();
        notice(t("Color names saved."));
      }
      if (form.id === "rename-form") {
        board = await mutate("/api/boards/" + board.id, {kind:"rename_board", revision:board.revision, name:$("#rename-name").value.trim()});
        state.board = board;
        renderBoard();
        $("#rename-dialog").close();
        notice(t("Board renamed."));
      }
      if (form.id === "board-form") {
        const result = await mutate("/api/boards", {id:requestID, name:$("#board-name").value.trim(), type_id:$("#board-type").value});
        dirtyForms.delete(form.id); $("#board-create").close(); navigate(result.url);
      }
      if (form.id === "type-form") {
        const name = $("#type-name").value.trim();
        state.types = await mutate("/api/types", {id:requestID, name, description:$("#type-description").value, columns:$$(".column-row input").map(i => i.value.trim())});
        renderTypes(); resetType(); htmx.process($("#types-list")); delete form.dataset.requestID; dirtyForms.delete(form.id);
        $("#type-feedback").textContent = t("“{name}” is ready to use.", {name}); $("#type-name").focus();
      }
      if (form.id === "card-form" || form.id === "quick-form") {
        const editing = form.id === "card-form";
        if (editing && !editingCard) throw new Error(t("This card was deleted. Your draft is kept for copying."));
        const id = editing ? editingCard.id : requestID;
        const payload = {kind:editing ? "edit_card" : "create_card", revision:board.revision, id,
          title:$(editing ? "#card-title" : "#quick-title").value.trim(), description:$(editing ? "#card-description" : "#quick-description").value,
          color:form.dataset.color, column_id:editing ? "" : board.column_ids[composer]};
        const composerID = composer !== null ? board.column_ids[composer] : null;
        board = await mutate("/api/boards/" + board.id, payload); state.board = board; dirtyForms.delete(form.id);
        if (editing) { if (composerID) composer = board.column_ids.indexOf(composerID); renderBoard(); $("#card-dialog").close(); }
        else { $("#planner-app").append($("#quick-card")); $("#quick-card").hidden = true; composer = null; renderBoard(); }
        $(`[data-edit="${id}"]`)?.focus({preventScroll:true}); notice(editing ? t("Card saved.") : t("Card added."));
      }
    } catch (error) {
      feedback.textContent = error.message;
      const reload = $("[data-reload-board]", form);
      if (reload) reload.hidden = $("#reload-current").hidden;
    }
    finally { if (submit.isConnected) submit.disabled = false; }
  });
  document.addEventListener("dragstart", event => {
    const typeRow = event.target.closest(".column-row");
    const columnHandle = event.target.closest("[data-pick-column]");
    const card = event.target.closest(".ticket");
    if (pendingDrag || (!typeRow && !columnHandle && !card) || event.target.closest(".color-trigger")) { event.preventDefault(); return; }
    dragging = typeRow ? {kind:"type", row:typeRow} : columnHandle ? {kind:"column", index:Number(columnHandle.dataset.pickColumn)} : {kind:"card", id:card.dataset.card};
    event.dataTransfer.setData("text/plain", dragging.kind);
    event.dataTransfer.effectAllowed = "move";
    (typeRow || columnHandle?.closest(".column") || card).classList.add("dragging");
  });
  function clearDrop() { $$(".drop-target,.drop-before,.drop-after,.dragging,.drop-column").forEach(el => el.classList.remove("drop-target", "drop-before", "drop-after", "dragging", "drop-column")); }
  document.addEventListener("dragover", event => {
    if (!dragging) return;
    const target = event.target.closest(dragging.kind === "type" ? ".column-row" : ".column");
    if (!target) return;
    event.preventDefault(); event.dataTransfer.dropEffect = "move";
    $$(".drop-target,.drop-before,.drop-after,.drop-column").forEach(el => el.classList.remove("drop-target", "drop-before", "drop-after", "drop-column"));
    if (dragging.kind === "card") {
      target.classList.add("drop-target");
      const card = $$(".ticket", target).find(c => c.dataset.card !== dragging.id && event.clientY < c.getBoundingClientRect().top + c.offsetHeight / 2);
      beforeDrop = card?.dataset.card || "end";
      card?.classList.add("drop-before");
    } else {
      const rect = target.getBoundingClientRect();
      const after = dragging.kind === "type" ? event.clientY > rect.top + rect.height / 2 : event.clientX > rect.left + rect.width / 2;
      beforeDrop = dragging.kind === "type" ? (after ? target.nextElementSibling : target) : Number(target.dataset.column) + (after ? 1 : 0);
      target.classList.add(after ? "drop-after" : dragging.kind === "type" ? "drop-before" : "drop-column");
    }
  });
  document.addEventListener("drop", event => {
    if (!dragging || pendingDrag) return;
    const target = event.target.closest(dragging.kind === "type" ? ".column-row" : ".column");
    if (!target) return;
    event.preventDefault();
    if (dragging.kind === "type") {
      dirtyForms.add("type-form");
      if (beforeDrop && beforeDrop !== dragging.row) beforeDrop.before(dragging.row);
      else if (!beforeDrop) $("#column-editor").append(dragging.row);
      dragging.row.classList.remove("picked");
      labelColumns(); $("[data-pick-type]", dragging.row).focus();
    } else requestMove({...dragging, column:Number(target.dataset.column), before:beforeDrop ?? (dragging.kind === "card" ? "end" : Number(target.dataset.column))});
    clearDrop(); dragging = null; beforeDrop = null;
  });
  document.addEventListener("dragend", () => { clearDrop(); dragging = null; beforeDrop = null; });
  document.addEventListener("htmx:beforeRequest", event => {
    if (busy) { event.preventDefault(); notice(t("Wait for the current change to finish.")); return; }
    if (dirtyForms.size && !window.confirm(t("Leave this page and discard the unsaved draft?"))) event.preventDefault();
  });
  document.addEventListener("htmx:afterSwap", event => {
    if (event.detail.target?.id === "planner-app") { readState(); $("#main").focus(); window.scrollTo(0,0); }
  });
  document.addEventListener("htmx:historyRestore", readState);
  window.addEventListener("beforeunload", event => { if (dirtyForms.size || busy) { event.preventDefault(); event.returnValue = ""; } });
  const theme = window.matchMedia("(prefers-color-scheme: dark)");
  const applyTheme = () => { document.documentElement.dataset.theme = theme.matches ? "dark" : "light"; };
  applyTheme(); theme.addEventListener("change", applyTheme);
  readState();
})();
