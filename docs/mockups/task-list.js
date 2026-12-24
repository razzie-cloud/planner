"use strict";

const hu = {
  "+ Add card":"+ Kártya hozzáadása",
  "Kanban":"Kanban",
  "Simple":"Egyszerű",
  "Filter by column":"Szűrés oszlop szerint",
  "Color filter":"Színszűrő",
  "Filter by color":"Szűrés szín szerint",
  "Name colors":"Színek elnevezése",
  "Rename board":"Tábla átnevezése",
  "Delete board":"Tábla törlése",
  "Delete board?":"Törlöd a táblát?",
  "Board name":"Tábla neve",
  "This permanently deletes the board and all its cards.":"Ez véglegesen törli a táblát és az összes kártyáját.",
  "Names appear as tooltips on this board. Leave a name empty to use the standard color name.":"A nevek ezen a táblán jelennek meg elemleírásként. Az alapértelmezett színnév használatához hagyd üresen a mezőt.",
  "{count} card":"{count} kártya",
  "{count} cards":"{count} kártya",
  "{visible} of {total} cards":"{visible} / {total} kártya",
  "Reset demo":"Minta visszaállítása",
  "Enter a board name.":"Adj meg egy táblanevet.",
  "No boards left. Reset the demo to start again.":"Nincs több tábla. A folytatáshoz állítsd vissza a mintát.",

  "Design preview":"Látványterv", "Light mode":"Világos mód", "Dark mode":"Sötét mód",
  "Your boards":"Tábláid", "Planner":"Tervező", "Manage your account":"Saját fiók kezelése",
  "Move to":"Áthelyezés ide", "Moved to":"Új oszlop", "New color":"Új szín",
  "View":"Nézet", "Columns":"Oszlopok", "List":"Lista", "All columns":"Minden oszlop",
  "All colors":"Minden szín", "Clear filters":"Szűrők törlése", "Column":"Oszlop", "Color":"Szín",
  "No matching cards":"Nincs találat", "Edit card":"Kártya szerkesztése",
  "+ New card":"+ Új kártya", "New card":"Új kártya", "Title":"Cím", "Cancel":"Mégse",
  "Save changes":"Módosítások mentése", "Enter a title.":"Adj meg egy címet.",
  "Slate":"Palaszürke", "Blue":"Kék", "Green":"Zöld", "Gold":"Arany", "Rose":"Rózsaszín",
  "Violet":"Lila", "Teal":"Pávakék", "Cyan":"Cián", "Lime":"Limezöld", "Orange":"Narancssárga",
  "Red":"Piros", "Pink":"Pink"
};
const colors = ["Slate","Blue","Green","Gold","Rose","Violet","Teal","Cyan","Lime","Orange","Red","Pink"];
const boards = [
  {name:"Home projects", type:"Kanban", columns:["To do","In progress","Done"], cards:[
    {title:"Pick up paint samples", column:"To do", color:"Blue"},
    {title:"Book the electrician", column:"To do", color:"Rose"},
    {title:"Measure the hallway shelves", column:"To do", color:"Blue"},
    {title:"Refinish the kitchen table", column:"In progress", color:"Gold"},
    {title:"Order new cabinet handles", column:"In progress", color:"Blue"},
    {title:"Replace the porch light", column:"Done", color:"Green"},
    {title:"Donate the old desk", column:"Done", color:"Violet"}
  ]},
  {name:"Weekend trip", type:"Simple", columns:["Ideas","Booked","Packed"], cards:[
    {title:"Find a lakeside trail", column:"Ideas", color:"Teal"},
    {title:"Reserve train seats", column:"Booked", color:"Orange"},
    {title:"Pack walking shoes", column:"Packed", color:"Green"}
  ]}
];
const $ = selector => document.querySelector(selector);
const root = document.documentElement;
const key = "planner.task-list.preview";
const state = JSON.parse(sessionStorage.getItem(key)) || {
  index:0, lang:navigator.language.startsWith("hu") ? "hu" : "en", boards
};
function save() { sessionStorage.setItem(key, JSON.stringify(state)); }
function t(key) { return state.lang === "hu" ? hu[key] : key; }
function element(tag, text, className = "") {
  const node = document.createElement(tag);
  node.className = className;
  node.textContent = text;
  return node;
}
function options(select, values, label, translate = false) {
  select.replaceChildren();
  if (label) select.add(new Option(t(label), ""));
  for (const value of values) select.add(new Option(translate ? t(value) : value, value));
}

let board;
function openBoard(index) {
  state.index = index;
  board = state.boards[index];
  root.lang = state.lang;
  document.title = (board?.name || t("Your boards")) + " · " + t("Planner") + " · Razzie Cloud";
  document.querySelectorAll("[data-copy]").forEach(node => node.textContent = t(node.dataset.copy));
  $(".service-name").textContent = t("Planner");
  $(".account-link").title = t("Manage your account");
  $("#language").textContent = state.lang === "hu" ? "English" : "Magyar";
  $("#theme").textContent = t(root.dataset.theme === "light" ? "Dark mode" : "Light mode");
  $("#board-views").setAttribute("aria-label", t("View"));
  $("nav").setAttribute("aria-label", t("Your boards"));
  $("#boards").replaceChildren(...state.boards.map(({name}, i) => {
    const item = element("li");
    const link = element("a", name);
    link.href = "task-list.html";
    if (i === index) link.setAttribute("aria-current", "page");
    link.onclick = event => { event.preventDefault(); openBoard(i); $("#"+board.view).focus(); };
    item.append(link);
    return item;
  }));
  $(".page-heading").hidden = $(".guide-row").hidden = $("#board-scroll").hidden = $("#delete-board").hidden = !board;
  if (!board) {
    notice.textContent = t("No boards left. Reset the demo to start again.");
    save();
    return;
  }
  board.view ??= matchMedia("(max-width:760px)").matches ? "list" : "columns";
  $("#board-heading").textContent = board.name;
  $("#board-kind").textContent = t(board.type || "Kanban");
  $("#rename-board").title = t("Rename board");
  $("#rename-board").setAttribute("aria-label", t("Rename board"));
  options($("#filter-column"), board.columns, "All columns");
  $("#filter-column").setAttribute("aria-label", t("Filter by column"));
  $("#filter-column").value = board.column || "";
  options($("#destination"), board.columns);
  options($("#shade"), colors, null, true);
  render();
}

const picker = element("div");
picker.popover = "auto";

document.body.append(picker);
const notice = element("div", "", "notice");
notice.setAttribute("role", "status");
$("#board-scroll").before(notice);

function changeColumn(card, column) {
  if (card.column === column) return;
  board.cards = board.cards.filter(item => item !== card);
  board.cards.push(card);
  card.column = column;
}

function quickControl(card, field) {
  const move = field === "column";
  const trigger = element("button", "", move ? "move-task" : "color-trigger");
  if (move) trigger.append(element("span", card.column));
  trigger.insertAdjacentHTML("beforeend", '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>');
  const label = t(move ? "Move to" : "Color");
  trigger.setAttribute("aria-label", [card.title, label, move ? card.column : t(card.color)].join(", "));
  if (!move) trigger.title = colorLabel(card.color);
  trigger.popoverTargetElement = picker;
  trigger.onclick = () => showPicker(card, move);
  return trigger;
}

function colorLabel(color) {
  const name = board.names?.[color];
  return name ? t(color) + " · " + name : t(color);
}

function showPicker(card, move) {
  const selected = move ? card.column : (card || board).color;
  if (move) picker.setAttribute("role", "group");
  else picker.removeAttribute("role");
  picker.id = move ? "move-picker" : "color-picker";
  picker.className = "color-picker";
  picker.setAttribute("aria-label", t(move ? "Move to" : card ? "Color" : "Filter by color"));
  picker.replaceChildren();
  if (move) picker.append(element("strong", t("Move to")));
  for (const value of move ? board.columns : colors) {
    const option = element("button", move ? value : "", move ? "destination" : "color-swatch tone-" + value.toLowerCase());
    if (!move) {
      option.append(element("span", "", "color-dot"));
      option.title = colorLabel(value);
      option.setAttribute("aria-label", option.title);
    }
    option.setAttribute("aria-pressed", value === selected);
    option.autofocus = value === selected;
    option.onclick = () => {
      picker.hidePopover();
      if (value === selected) return;
      if (move) changeColumn(card, value);
      else (card || board).color = value;
      render(card, move ? "column" : "color");
      if (card) notice.textContent = card.title + " · " + (move ? t("Moved to") + " · " + value : t("New color") + " · " + t(value));
    };
    picker.append(option);
  }
  if (!card) {
    const all = element("button", t("All colors"), "all-colors secondary outline");
    all.autofocus = !selected;
    all.onclick = () => { picker.hidePopover(); board.color = ""; render(); };
    const names = element("button", t("Name colors"), "name-colors secondary outline");
    names.onclick = () => { picker.hidePopover(); boardAction("Name colors"); };
    picker.append(all, names);
  }
}

$("#filter-board").popoverTargetElement = picker;
$("#filter-board").onclick = () => showPicker(null, false);

picker.onkeydown = event => {
  const step = picker.id === "move-picker" ? 1 : 4;
  const delta = {ArrowDown:step, ArrowUp:-step, ArrowLeft:-1, ArrowRight:1}[event.key];
  if (!delta) return;
  event.preventDefault();
  const buttons = [...picker.querySelectorAll("button")];
  buttons[(buttons.indexOf(document.activeElement) + delta + buttons.length) % buttons.length].focus();
};

function ticket(card, list) {
  const frame = element("div", "", "ticket tone-" + card.color.toLowerCase());
  const title = element("button", card.title, "ticket-title");
  title.onclick = () => edit(card);
  const top = element("div", "", "ticket-top");
  top.append(title, quickControl(card, "color"));
  frame.append(top);
  if (list) frame.append(quickControl(card, "column"));
  return frame;
}

function render(changed, field) {
  notice.textContent = "";
  let focusTarget;
  const list = board.view === "list";
  $(".workspace").toggleAttribute("data-list-view", list);
  for (const button of $("#board-views").children) button.setAttribute("aria-pressed", button.id === board.view);
  board.column = $("#filter-column").value;
  $("#filter-column").hidden = !list;
  const filter = $("#filter-board");
  const swatches = board.color ? [board.color] : ["Blue", "Gold", "Rose"];
  filter.replaceChildren(...swatches.map(color => element("span", "", "color-dot tone-" + color.toLowerCase())), t(board.color || "Color filter"));
  filter.title = board.color ? colorLabel(board.color) : t("Filter by color");
  filter.setAttribute("aria-label", board.color ? t("Filter by color") + " · " + filter.title : t("Color filter"));
  $("#clear").hidden = !board.color && !(list && board.column);
  const container = $("#cards");
  container.replaceChildren();
  let count = 0;
  for (const column of board.columns) {
    if (list && board.column && column !== board.column) continue;
    const matches = board.cards.filter(card => card.column === column && (!board.color || card.color === board.color));
    count += matches.length;
    const stack = element("div", "", "card-list");
    if (!list) {
      const section = element("section", "", "column");
      const head = element("div", "", "column-head");
      head.append(element("h2", column), element("span", matches.length, "column-count"));
      const add = element("button", t("+ Add card"), "column-add");
      add.onclick = () => { edit(null); $("#destination").value = column; };
      section.append(head, stack, add);
      container.append(section);
    }
    for (const card of matches) {
      const frame = ticket(card, list);
      (list ? container : stack).append(frame);
      if (card === changed) focusTarget = frame.querySelector(field === "column" ? ".move-task" : ".color-trigger");
    }
  }
  $("#count").textContent = $("#clear").hidden
    ? t(count === 1 ? "{count} card" : "{count} cards").replace("{count}", count)
    : t("{visible} of {total} cards").replace("{visible}", count).replace("{total}", board.cards.length);
  if (!count && list && !$("#clear").hidden) container.append(element("p", t("No matching cards"), "muted"));
  save();
  if (changed) (focusTarget || $("#clear")).focus();
}

$("#language").onclick = () => {
  state.lang = state.lang === "en" ? "hu" : "en";
  openBoard(state.index);
};
$("#theme").onclick = () => location.href = root.dataset.theme === "light" ? "dark/task-list.html" : "../task-list.html";
for (const button of $("#board-views").children) button.onclick = () => { board.view = button.id; render(); };
$("#filter-column").onchange = () => render();
$("#clear").onclick = () => {
  board.color = "";
  if (board.view === "list") $("#filter-column").value = "";
  render();
  $(board.view === "list" ? "#filter-column" : "#filter-board").focus();
};

let editing;
function edit(card) {
  editing = card;
  $("#editor-heading").textContent = t(card ? "Edit card" : "New card");
  $("#title").value = card?.title || "";
  $("#destination").value = card?.column || (board.view === "list" && board.column) || board.columns[0];
  $("#shade").value = card?.color || (board.view === "list" && board.color) || colors[0];
  $("#error").textContent = "";
  $("dialog").showModal();
}
$("#new-card").onclick = () => edit(null);
$("#cancel").onclick = () => $("dialog").close();
$("form").addEventListener("htmx:beforeRequest", event => {
  if (!$("#title").value.trim()) {
    event.preventDefault();
    $("#error").textContent = t("Enter a title.");
    $("#title").focus();
  }
});
$("form").addEventListener("htmx:afterRequest", event => {
  if (!event.detail.successful || !$("dialog").open) return;
  const card = editing || {};
  changeColumn(card, $("#destination").value);
  Object.assign(card, {title:$("#title").value.trim(), color:$("#shade").value});
  $("dialog").close();
  render();
  $("#"+board.view).focus();
});

const dialog = $("#board-dialog");
function boardAction(action) {
  dialog.dataset.action = action;
  const fields = $("#fields");
  fields.replaceChildren();
  $("#action-error").textContent = "";
  $("#action-heading").textContent = t(action);
  $("#apply").textContent = t(action === "Delete board?" ? "Delete board" : "Save changes");
  if (action === "Rename board") {
    const name = element("input");
    name.id = "rename-name";
    name.maxLength = 100;
    name.value = board.name;
    const label = element("label", t("Board name"));
    label.append(name);
    fields.append(label);
  } else if (action === "Name colors") {
    fields.append(element("p", t("Names appear as tooltips on this board. Leave a name empty to use the standard color name."), "hint"));
    for (const color of colors) {
      const row = element("div", "", "color-name-row");
      const label = element("label", t(color));
      label.prepend(element("span", "", "color-dot tone-" + color.toLowerCase()));
      const input = element("input");
      input.id = label.htmlFor = "name-" + color;
      input.value = board.names?.[color] || "";
      input.maxLength = 80;
      row.append(label, input);
      fields.append(row);
    }
  } else {
    fields.append(element("strong", board.name), element("p", t("This permanently deletes the board and all its cards.")));
  }
  dialog.showModal();
}
$("#rename-board").onclick = () => boardAction("Rename board");
$("#delete-board").onclick = () => boardAction("Delete board?");
$("#dismiss").onclick = () => dialog.close();
$("#reset").onclick = () => { sessionStorage.removeItem(key); location.reload(); };
dialog.addEventListener("htmx:beforeRequest", event => {
  const name = $("#rename-name");
  if (name && !name.value.trim()) {
    event.preventDefault();
    $("#action-error").textContent = t("Enter a board name.");
    name.focus();
  }
});
dialog.addEventListener("htmx:afterRequest", event => {
  if (!event.detail.successful || !dialog.open) return;
  if (dialog.dataset.action === "Rename board") board.name = $("#rename-name").value.trim();
  else if (dialog.dataset.action === "Name colors") {
    board.names = Object.fromEntries(colors.map(color => [color, $("#name-" + color).value.trim()]));
  } else {
    state.boards.splice(state.index, 1);
    state.index = 0;
  }
  dialog.close();
  openBoard(state.index);
});
openBoard(state.index);
