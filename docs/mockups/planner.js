/* Browser-tab fixtures only. Mutations fetch an authored GET receipt first. */
(() => {
  "use strict";
  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
  const escape = value => String(value).replace(/[&<>"']/g, c => ({"&":"&amp;", "<":"&lt;", ">":"&gt;", '"':"&quot;", "'":"&#39;"}[c]));
  const colors = ["Slate", "Blue", "Green", "Gold", "Rose", "Violet"];
  const parser = new commonmark.Parser();
  const writer = new commonmark.HtmlRenderer({safe: true});
  const params = new URLSearchParams(location.search);
  const empty = params.get("empty") === "1";
  const storageKey = "planner-preview-v1" + (empty ? "-empty" : "");
  const fresh = () => ({
    version: 1, serial: 8,
    types: [
      {id:"simple", name:"Simple", description:"A little structure for everyday plans.", columns:["To do", "Doing", "Done"], builtin:true},
      {id:"kanban", name:"Kanban", description:"Keep ideas in **Backlog**, then pull them into your day.\n\nMove each card when you’re ready.", columns:["Backlog", "To do", "In progress", "Done"], builtin:true},
      {id:"weekly", name:"Weekly plan", description:"Spread the week out in front of you. **You** decide what goes where.", columns:["Monday", "Tuesday", "Wednesday", "Thursday", "Friday"], builtin:true}
    ],
    boards: empty ? [] : [
      {id:"home", name:"Home projects", type:"Kanban", columns:["Backlog", "To do", "In progress", "Done"], cards:[
        {id:"1", title:"A reading corner by the window", description:"A comfy chair, a warm light, and a place to put a book.\n\n- Measure the space\n- Look for a second-hand chair", color:"Gold", column:0},
        {id:"2", title:"Try a tiny herb garden", description:"Start with **basil** and mint. Find pots for the kitchen windowsill.", color:"Green", column:0},
        {id:"3", title:"Sort the hallway cupboard", description:"Make room for the things we actually use.", color:"Slate", column:1},
        {id:"4", title:"Pick photos for the wall", description:"Choose six favorites from the summer trip.\n\nPrint sizes: `13 × 18 cm`.", color:"Rose", column:1},
        {id:"5", title:"Build the little bookshelf", description:"The pieces are ready.\n\n1. Sand the edges\n2. Apply the finish\n3. Put it all together", color:"Blue", column:2},
        {id:"6", title:"Find a home for the spare cables", description:"Labeled boxes. A surprisingly satisfying afternoon.", color:"Violet", column:3}
      ]},
      {id:"weekend", name:"Weekend ideas", type:"Simple", columns:["To do", "Doing", "Done"], cards:[]}
    ]
  });
  let state;
  let storageAvailable = true;
  try { state = JSON.parse(sessionStorage.getItem(storageKey)); } catch (_) { storageAvailable = false; }
  if (!state || state.version !== 1 || !Array.isArray(state.boards) || !Array.isArray(state.types)) state = fresh();
  let board = state.boards.find(b => b.id === params.get("board")) || state.boards[0];
  let editingCard = null;
  let dragging = null;
  let pendingDrag = null;
  let pendingColor = null;
  let beforeDrop = null;
  let picked = null;
  let colorSource = null;
  let composer = null;
  const screen = document.body.dataset.screen;

  function save() {
    try { sessionStorage.setItem(storageKey, JSON.stringify(state)); }
    catch (_) { storageAvailable = false; }
  }
  function notice(message) {
    $("#feedback").textContent = message + (!storageAvailable ? " Browser storage is unavailable; this view resets on navigation." : "");
  }
  function nextID() { return String(state.serial++); }
  function pageURL(file, id) {
    const url = new URL(file, location.href);
    if (empty) url.searchParams.set("empty", "1");
    if (id) url.searchParams.set("board", id);
    return url.href;
  }
  function markdown(value) {
    const template = document.createElement("template");
    template.innerHTML = writer.render(parser.parse(value));
    // Keep previews local: Markdown images are shown as alt text without fetching.
    $$("img", template.content).forEach(img => img.replaceWith(document.createTextNode("[Image: " + (img.alt || "image") + "]")));
    $$("h1,h2", template.content).forEach(heading => {
      const replacement = document.createElement("h3");
      replacement.append(...heading.childNodes);
      heading.replaceWith(replacement);
    });
    return template.innerHTML;
  }
  function refreshPreview(input) {
    $("#" + input.dataset.preview).innerHTML = input.value.trim() ? markdown(input.value) : '<p class="muted">Nothing to preview yet.</p>';
  }
  function descriptionText(value) {
    const template = document.createElement("template");
    template.innerHTML = markdown(value);
    return template.content.textContent.trim().replace(/\s+/g, " ");
  }
  function colorTrigger(color, id, label) {
    return `<button type="button" class="color-trigger tone-${color.toLowerCase()}" data-color="${id}" aria-label="Color for ${escape(label)}: ${color}" title="${color}; change color" aria-controls="color-picker" aria-expanded="false"><span class="color-dot" aria-hidden="true"></span></button>`;
  }
  const grip = '<svg width="14" height="18" viewBox="0 0 14 18" fill="currentColor" aria-hidden="true"><circle cx="4" cy="4" r="1.2"/><circle cx="10" cy="4" r="1.2"/><circle cx="4" cy="9" r="1.2"/><circle cx="10" cy="9" r="1.2"/><circle cx="4" cy="14" r="1.2"/><circle cx="10" cy="14" r="1.2"/></svg>';
  function placeCard(column, before = "end", title = "Place here") {
    return picked?.kind === "card" ? `<button type="button" class="place-card" data-place-card="${column}" data-before="${before}" aria-label="${escape(title)}">Place here</button>` : "";
  }
  function renderBoard() {
    if (!board) {
      $("#board-heading").textContent = "Your first board awaits";
      $("#new-card").hidden = true;
      $("#board-scroll").innerHTML = `<article class="empty-state"><h2>Make room for a plan.</h2><a role="button" href="${pageURL("boards.html")}">Create a board</a></article>`;
      $("#board-total").textContent = "0 cards";
      return;
    }
    $("#board-heading").textContent = board.name;
    $("#board-kind").textContent = board.type;
    document.title = board.name + " · Planner concept · Razzie Cloud";
    $("#board-total").textContent = board.cards.length + (board.cards.length === 1 ? " card" : " cards");
    const placeColumn = i => picked?.kind === "column" ? `<button type="button" class="place-column" data-place-column="${i}" aria-label="Place column ${i < board.columns.length ? "before " + escape(board.columns[i]) : "at the end"}">Place here</button>` : "";
    if (composer !== null) document.body.append($("#quick-card"));
    $("#board").innerHTML = board.columns.map((name, i) => {
      const cards = board.cards.filter(c => c.column === i);
      return `${placeColumn(i)}<section class="column${picked?.kind === "column" && picked.index === i ? " picked" : ""}" data-column="${i}" aria-labelledby="column-${i}"><div class="column-head"><button type="button" class="drag-handle" draggable="true" data-pick-column="${i}" aria-label="Move column ${escape(name)}" aria-pressed="${picked?.kind === "column" && picked.index === i}" title="Drag column, or click to place">${grip}</button><h2 id="column-${i}">${escape(name)}</h2><span class="column-count">${cards.length}</span></div><div class="card-list">${cards.map(card => `${placeCard(i, card.id, "Place before " + card.title)}<article class="ticket tone-${card.color.toLowerCase()}${picked?.kind === "card" && picked.id === card.id ? " picked" : ""}" draggable="true" data-card="${card.id}" aria-label="${escape(card.title)}"><div class="ticket-top"><button type="button" class="drag-handle" data-pick-card="${card.id}" aria-label="Move ${escape(card.title)}" aria-pressed="${picked?.kind === "card" && picked.id === card.id}" title="Drag card, or click to place">${grip}</button><button type="button" class="ticket-title" data-edit="${card.id}">${escape(card.title)}</button>${colorTrigger(card.color, card.id, card.title)}</div>${card.description ? `<p class="ticket-summary">${escape(descriptionText(card.description))}</p>` : ""}</article>`).join("")}${placeCard(i, "end", "Place at the end of " + name)}</div><button type="button" class="column-add" data-add="${i}">+ Add card</button></section>`;
    }).join("") + placeColumn(board.columns.length);
    $("#placement-status").hidden = !picked;
    if (picked) {
      const title = picked.kind === "card" ? board.cards.find(c => c.id === picked.id).title : board.columns[picked.index];
      $("#placement-copy").textContent = `Moving “${title}”. Choose a place on the board.`;
    }
    if (composer !== null) mountComposer();
  }
  function renderBoards() {
    $("#boards-empty").hidden = state.boards.length > 0;
    $("#boards-list").innerHTML = state.boards.map(b => `<article class="board-tile"><span class="eyebrow">${escape(b.type)}</span><h2><a href="${pageURL("index.html", b.id)}">${escape(b.name)}</a></h2><ol class="mini-columns" aria-label="Columns in order">${b.columns.map((name, i) => `<li><span>${escape(name)}</span><small>${b.cards.filter(c => c.column === i).length}</small></li>`).join("")}</ol><small>${b.cards.length} cards · ${b.columns.length} columns</small></article>`).join("");
  }
  function renderTypes() {
    $("#types-list").innerHTML = state.types.map(type => `<article class="type-card"><div class="section-heading"><h2>${escape(type.name)}</h2><span class="badge">${type.builtin ? "Starter" : "Custom"}</span></div>${type.description ? `<div class="markdown">${markdown(type.description)}</div>` : '<p class="hint">No description</p>'}<ol class="column-chips" aria-label="Columns in order">${type.columns.map(c => `<li>${escape(c)}</li>`).join("")}</ol><button type="button" class="secondary outline" data-use-type="${escape(type.id)}">Create board</button></article>`).join("");
  }
  function render() {
    if (screen === "board") renderBoard();
    if (screen === "boards") renderBoards();
    if (screen === "types") renderTypes();
    const link = $('.sidebar a[href^="index.html"]');
    if (link) {
      link.parentElement.hidden = !board;
      if (board) { link.lastChild.textContent = board.name; link.href = pageURL("index.html", board.id); }
    }
  }
  let opener;
  let boardOpener;
  function openDialog(id, trigger) {
    opener = trigger || document.activeElement;
    const dialog = $(id);
    $$(".form-feedback", dialog).forEach(el => { el.textContent = ""; });
    dialog.showModal();
  }
  $$("dialog").forEach(dialog => dialog.addEventListener("close", () => {
    if (document.activeElement !== document.body && !dialog.contains(document.activeElement)) return;
    if (opener?.isConnected) opener.focus();
    else $("#main").focus();
  }));
  function openBoard(typeID, trigger) {
    if (!$("#board-create").hidden) { $("#board-name").focus(); return; }
    boardOpener = trigger;
    $("#board-form").reset();
    $("#board-type").innerHTML = state.types.map(t => `<option value="${escape(t.id)}">${escape(t.name)} · ${t.columns.length} columns</option>`).join("");
    $("#board-type").value = typeID || "kanban";
    previewType();
    $("#board-create").hidden = false;
    $("#boards-content")?.classList.add("creating-board");
    $("#board-name").focus();
  }
  function previewType() {
    const type = state.types.find(t => t.id === $("#board-type").value);
    $("#board-type-preview").innerHTML = `<div class="markdown">${markdown(type.description)}</div><ol class="column-chips" aria-label="Starting columns">${type.columns.map(c => `<li>${escape(c)}</li>`).join("")}</ol>`;
  }
  function openCard(id, trigger) {
    editingCard = id ? board.cards.find(c => c.id === id) : null;
    $("#card-form").reset();
    $("#card-dialog-title").textContent = "Edit card";
    $("#save-card").textContent = "Save changes";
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
    $(".column-add", column).hidden = true;
    column.append($("#quick-card"));
    $("#quick-card").hidden = false;
  }
  function openComposer(column) {
    if (composer !== null) {
      $("#quick-title").focus();
      return;
    }
    composer = column;
    $("#quick-form").reset();
    $("#quick-feedback").textContent = "";
    refreshPreview($("#quick-description"));
    mountComposer();
    $("#quick-title").focus();
  }
  function closeComposer() {
    const column = composer;
    document.body.append($("#quick-card"));
    $("#quick-card").hidden = true;
    composer = null;
    renderBoard();
    $(`[data-add="${column}"]`)?.focus();
  }
  function clearPick() {
    const previous = picked;
    picked = null;
    renderBoard();
    if (previous) $(previous.kind === "card" ? `[data-pick-card="${previous.id}"]` : `[data-pick-column="${previous.index}"]`)?.focus({preventScroll:true});
  }
  function requestMove(move) {
    if (pendingDrag) return;
    pendingDrag = move;
    $("#drag-save").click();
  }
  function moveCard(id, column, beforeID) {
    const card = board.cards.find(c => c.id === id);
    if (beforeID === id) return;
    board.cards = board.cards.filter(c => c !== card);
    card.column = column;
    let position = board.cards.findIndex(c => c.id === beforeID && c.column === column);
    if (position < 0) {
      const last = board.cards.findLastIndex(c => c.column === column);
      position = last < 0 ? board.cards.length : last + 1;
    }
    board.cards.splice(position, 0, card);
    return `Moved “${card.title}” to ${board.columns[column]}.`;
  }
  function moveColumn(from, before) {
    const order = board.columns.map((_, i) => i).filter(i => i !== from);
    const position = order.indexOf(before);
    order.splice(position < 0 ? order.length : position, 0, from);
    const name = board.columns[from];
    board.columns = order.map(i => board.columns[i]);
    if (composer !== null) composer = order.indexOf(composer);
    board.cards.forEach(card => { card.column = order.indexOf(card.column); });
    return `Moved column “${name}”.`;
  }
  function openColor(button) {
    const picker = $("#color-picker");
    const same = colorSource === button && picker.matches(":popover-open");
    if (picker.matches(":popover-open")) picker.hidePopover();
    if (same) return;
    (button.closest("dialog") || document.body).append(picker);
    colorSource = button;
    const current = button.dataset.color === "editor" ? $("#card-form").dataset.color : board.cards.find(c => c.id === button.dataset.color).color;
    picker.innerHTML = colors.map(color => `<button type="button" class="color-swatch tone-${color.toLowerCase()}" data-swatch="${color}" title="${color}" aria-label="${color}" aria-pressed="${color === current}"><span class="color-dot" aria-hidden="true"></span></button>`).join("");
    button.classList.add("picker-anchor");
    button.setAttribute("aria-expanded", "true");
    picker.showPopover({source:button});
    $('[aria-pressed="true"]', picker).focus({preventScroll:true});
  }
  $("#color-picker")?.addEventListener("toggle", event => {
    if (event.newState === "closed") {
      $$(".picker-anchor").forEach(button => { button.classList.remove("picker-anchor"); button.setAttribute("aria-expanded", "false"); });
    }
  });
  function columnRow(value = "") {
    const row = document.createElement("div");
    row.className = "column-row";
    row.innerHTML = `<button type="button" class="drag-handle" draggable="true" data-pick-type title="Drag column, or click to place">${grip}</button><input required maxlength="80" value="${escape(value)}" aria-describedby="columns-help"><button type="button" class="remove-column" data-column-remove>×</button>`;
    $("#column-editor").append(row);
    labelColumns();
    return row;
  }
  function labelColumns() {
    const rows = $$(".column-row");
    $$(".place-type").forEach(button => button.remove());
    rows.forEach((row, i) => {
      $("input", row).setAttribute("aria-label", `Column ${i + 1} name`);
      $("[data-pick-type]", row).setAttribute("aria-label", `Move column ${i + 1}`);
      $("[data-pick-type]", row).setAttribute("aria-pressed", String(row.classList.contains("picked")));
      $("[data-column-remove]", row).setAttribute("aria-label", `Remove column ${i + 1}`);
      $("[data-column-remove]", row).disabled = rows.length === 1;
    });
    if ($(".column-row.picked")) {
      rows.forEach((row, i) => row.insertAdjacentHTML("beforebegin", `<button type="button" class="place-type" data-place-type="${i}">Place here</button>`));
      $("#column-editor").insertAdjacentHTML("beforeend", `<button type="button" class="place-type" data-place-type="${rows.length}">Place at the end</button>`);
    }
  }
  function resetType() {
    $("#type-form").reset();
    $("#column-editor").replaceChildren();
    ["To do", "Doing", "Done"].forEach(columnRow);
    refreshPreview($("#type-description"));
    $("#type-feedback").textContent = "";
  }

  document.addEventListener("click", event => {
    const button = event.target.closest("button");
    if (!button) return;
    if (button.hasAttribute("data-close")) button.closest("dialog").close();
    if (button.hasAttribute("data-close-board")) { $("#board-create").hidden = true; $("#boards-content")?.classList.remove("creating-board"); boardOpener?.focus(); }
    if (button.hasAttribute("data-color")) openColor(button);
    if (button.hasAttribute("data-swatch")) {
      if (pendingColor) return;
      const color = button.dataset.swatch;
      if (colorSource.dataset.color === "editor") {
        $("#card-form").dataset.color = color;
        colorSource.className = "color-trigger tone-" + color.toLowerCase();
        colorSource.setAttribute("aria-label", "Card color: " + color);
        colorSource.title = color + "; change color";
        $("#color-picker").hidePopover(); colorSource.focus();
      } else {
        pendingColor = {id:colorSource.dataset.color, color};
        $("#color-save").click();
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
    if (button.id === "new-card" || button.hasAttribute("data-add")) openComposer(Number(button.dataset.add || 0));
    if (button.hasAttribute("data-edit")) openCard(button.dataset.edit, button);
    if (button.id === "add-column") { const row = columnRow(); $("input", row).focus(); }
    if (button.id === "new-type") { $("#board-create").hidden = true; $("#type-name").focus(); }
    if (button.id === "reset-type") { resetType(); $("#type-name").focus(); }
    if (button.id === "reset-demo") {
      state = fresh(); save(); location.href = pageURL("boards.html");
    }
    const row = button.closest(".column-row");
    if (row && button.hasAttribute("data-pick-type")) {
      const wasPicked = row.classList.contains("picked");
      $$(".column-row.picked").forEach(el => el.classList.remove("picked"));
      if (!wasPicked) row.classList.add("picked");
      labelColumns();
      button.focus();
    }
    if (row && button.hasAttribute("data-column-remove")) {
      const next = row.nextElementSibling?.closest(".column-row") || row.previousElementSibling?.closest(".column-row");
      row.remove(); labelColumns();
      $("input", next || $(".column-row")).focus();
    }
    if (button.hasAttribute("data-place-type")) {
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
    if (event.target.hasAttribute("data-swatch") && ["ArrowRight", "ArrowDown", "ArrowLeft", "ArrowUp"].includes(event.key)) {
      event.preventDefault();
      const swatches = $$("[data-swatch]");
      const delta = ["ArrowRight", "ArrowDown"].includes(event.key) ? 1 : -1;
      swatches[(swatches.indexOf(event.target) + delta + swatches.length) % swatches.length].focus();
    }
  });
  document.addEventListener("input", event => {
    if (event.target.dataset.preview) refreshPreview(event.target);
    event.target.setCustomValidity?.("");
  });
  document.addEventListener("change", event => {
    if (event.target.id === "board-type") previewType();
  });
  // Validate whitespace and capture the browser draft before HTMX requests it.
  document.addEventListener("submit", event => {
    const form = event.target;
    if (!form.matches("[hx-get]")) return;
    for (const input of $$("input[required]", form)) {
      input.setCustomValidity(input.value.trim() ? "" : "Please enter a name or title.");
    }
    if (!form.reportValidity()) { event.preventDefault(); event.stopPropagation(); return; }
    if (form.id === "board-form") {
      const type = state.types.find(t => t.id === $("#board-type").value);
      form.previewDraft = {id:nextID(), name:$("#board-name").value.trim(), type:type.name, columns:[...type.columns], cards:[]};
    }
    if (form.id === "type-form") {
      form.previewDraft = {id:nextID(), name:$("#type-name").value.trim(), description:$("#type-description").value, columns:$$(".column-row input").map(i => i.value.trim()), builtin:false};
    }
    if (form.id === "card-form") {
      form.previewDraft = {id:editingCard?.id || nextID(), title:$("#card-title").value.trim(), description:$("#card-description").value, color:form.dataset.color, column:editingCard.column};
    }
    if (form.id === "quick-form") form.previewDraft = {id:nextID(), title:$("#quick-title").value.trim(), description:$("#quick-description").value, color:"Slate", column:composer};
  }, true);
  document.addEventListener("htmx:afterRequest", event => {
    const form = event.detail.elt;
    const success = event.detail.successful;
    if (form.id === "color-save" && pendingColor) {
      const card = board.cards.find(c => c.id === pendingColor.id);
      if (success) {
        card.color = pendingColor.color;
        $("#color-picker").hidePopover();
        save(); renderBoard();
        $(`[data-color="${card.id}"]`).focus({preventScroll:true});
        notice(`“${card.title}” is now ${card.color.toLowerCase()}. Preview only.`);
      } else {
        notice("Could not apply the sample color. The previous color is kept; try again.");
      }
      pendingColor = null;
      return;
    }
    if (form.id === "drag-save") {
      if (success && pendingDrag) {
        const move = pendingDrag;
        const message = move.kind === "card" ? moveCard(move.id, move.column, move.before) : moveColumn(move.index, move.before);
        picked = null; save(); renderBoard();
        const index = move.before > move.index ? move.before - 1 : move.before;
        $(move.kind === "card" ? `[data-pick-card="${move.id}"]` : `[data-pick-column="${index}"]`)?.focus({preventScroll:true});
        if (message) notice(message + " Preview only.");
      }
      if (!success) notice("Could not apply the sample move. Nothing moved; try again.");
      pendingDrag = null;
      return;
    }
    const draft = form.previewDraft;
    if (!draft) return;
    if (!success) {
      $(".form-feedback", form).textContent = "Could not load the preview receipt. Your draft is still here. Try again.";
      return;
    }
    if (form.id === "board-form") {
      state.boards.push(draft); save();
      location.href = pageURL("index.html", draft.id);
    }
    if (form.id === "type-form") {
      state.types.push(draft); save(); renderTypes(); resetType();
      $("#type-feedback").textContent = `“${draft.name}” is ready to use. Preview only.`;
      $("#type-name").focus();
    }
    if (form.id === "card-form") {
      Object.assign(editingCard, draft);
      save(); renderBoard(); $("#card-dialog").close();
      $(`[data-edit="${draft.id}"]`).focus({preventScroll:true});
      notice(`“${draft.title}” updated. Preview only.`);
    }
    if (form.id === "quick-form") {
      board.cards.push(draft); save();
      document.body.append($("#quick-card")); $("#quick-card").hidden = true; composer = null;
      renderBoard(); $(`[data-edit="${draft.id}"]`).focus({preventScroll:true});
      notice(`“${draft.title}” added. Preview only.`);
    }
    delete form.previewDraft;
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
      if (beforeDrop && beforeDrop !== dragging.row) beforeDrop.before(dragging.row);
      else if (!beforeDrop) $("#column-editor").append(dragging.row);
      dragging.row.classList.remove("picked");
      labelColumns(); $("[data-pick-type]", dragging.row).focus();
    } else requestMove({...dragging, column:Number(target.dataset.column), before:beforeDrop ?? (dragging.kind === "card" ? "end" : Number(target.dataset.column))});
    clearDrop(); dragging = null; beforeDrop = null;
  });
  document.addEventListener("dragend", () => { clearDrop(); dragging = null; beforeDrop = null; });
  $$("a[href]").forEach(link => {
    const url = new URL(link.href);
    if (url.origin === location.origin && empty) { url.searchParams.set("empty", "1"); link.href = url.href; }
  });
  const theme = new URL($("#theme-link").href);
  if (board && screen === "board") theme.searchParams.set("board", board.id);
  if (empty) theme.searchParams.set("empty", "1");
  $("#theme-link").href = theme.href;
  if (screen === "types") resetType();
  render();
  if (!storageAvailable) notice("Browser storage is unavailable. Changes last only in this view.");
  document.body.dataset.ready = "true";
})();
