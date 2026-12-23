"use strict";

const hu = {
  "Design preview":"Látványterv", "Light mode":"Világos mód", "Dark mode":"Sötét mód",
  "Your boards":"Tábláid", "Planner":"Tervező", "Manage your account":"Saját fiók kezelése",
  "Move to":"Áthelyezés ide", "Moved to":"Új oszlop", "New color":"Új szín",
  "View":"Nézet", "Columns":"Oszlopok", "List":"Lista", "All columns":"Minden oszlop",
  "All colors":"Minden szín", "Clear filters":"Szűrők törlése", "Column":"Oszlop", "Color":"Szín",
  "No matching cards":"Nincs találat", "Cards":"Kártyák", "Edit card":"Kártya szerkesztése",
  "+ New card":"+ Új kártya", "New card":"Új kártya", "Title":"Cím", "Cancel":"Mégse",
  "Save changes":"Módosítások mentése", "Enter a title.":"Adj meg egy címet.",
  "Slate":"Palaszürke", "Blue":"Kék", "Green":"Zöld", "Gold":"Arany", "Rose":"Rózsaszín",
  "Violet":"Lila", "Teal":"Pávakék", "Cyan":"Cián", "Lime":"Limezöld", "Orange":"Narancssárga",
  "Red":"Piros", "Pink":"Pink"
};
const colors = ["Slate","Blue","Green","Gold","Rose","Violet","Teal","Cyan","Lime","Orange","Red","Pink"];
const boards = [
  {name:"Home projects", columns:["To do","In progress","Done"], cards:[
    {title:"Pick up paint samples", column:"To do", color:"Blue"},
    {title:"Book the electrician", column:"To do", color:"Rose"},
    {title:"Measure the hallway shelves", column:"To do", color:"Blue"},
    {title:"Refinish the kitchen table", column:"In progress", color:"Gold"},
    {title:"Order new cabinet handles", column:"In progress", color:"Blue"},
    {title:"Replace the porch light", column:"Done", color:"Green"},
    {title:"Donate the old desk", column:"Done", color:"Violet"}
  ]},
  {name:"Weekend trip", columns:["Ideas","Booked","Packed"], cards:[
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
  board.view ??= matchMedia("(max-width:760px)").matches ? "list" : "columns";
  root.lang = state.lang;
  document.title = board.name + " · " + t("Planner") + " · Razzie Cloud";
  document.querySelectorAll("[data-copy]").forEach(node => node.textContent = t(node.dataset.copy));
  $(".service-name").textContent = t("Planner");
  $(".account-link").title = t("Manage your account");
  $("#language").textContent = state.lang === "hu" ? "English" : "Magyar";
  $("#theme").textContent = t(root.dataset.theme === "light" ? "Dark mode" : "Light mode");
  $("#views").setAttribute("aria-label", t("View"));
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
  $("h1").textContent = board.name;
  options($("#column"), board.columns, "All columns");
  options($("#color"), colors, "All colors", true);
  $("#column").setAttribute("aria-label", t("Column"));
  $("#color").setAttribute("aria-label", t("Color"));
  $("#column").value = board.column || "";
  $("#color").value = board.color || "";
  options($("#destination"), board.columns);
  options($("#shade"), colors, null, true);
  render();
}

const picker = element("div");
picker.popover = "auto";
picker.setAttribute("role", "group");
document.body.append(picker);
const notice = element("div", "", "notice");
notice.setAttribute("role", "status");
$("#cards").before(notice);

function changeColumn(card, column) {
  if (card.column === column) return;
  board.cards = board.cards.filter(item => item !== card);
  board.cards.push(card);
  card.column = column;
}

function quickControl(card, field) {
  const move = field === "column";
  const trigger = element("button", move ? card.column : "", move ? "move" : "color-trigger");
  trigger.insertAdjacentHTML("beforeend", '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>');
  const label = t(move ? "Move to" : "Color");
  trigger.setAttribute("aria-label", [card.title, label, move ? card.column : t(card.color)].join(", "));
  trigger.popoverTargetElement = picker;
  trigger.onclick = () => {
    picker.className = move ? "color-picker destinations" : "color-picker";
    picker.setAttribute("aria-label", label);
    picker.replaceChildren();
    if (move) picker.append(element("strong", label));
    for (const value of move ? board.columns : colors) {
      const current = value === card[field];
      const option = element("button", move ? value : "", move ? "destination" : "color-swatch tone-" + value.toLowerCase());
      if (!move) {
        option.append(element("span", "", "color-dot"));
        option.title = t(value);
        option.setAttribute("aria-label", t(value));
      }
      option.setAttribute("aria-pressed", current);
      option.autofocus = current;
      option.onclick = () => {
        picker.hidePopover();
        if (current) return;
        if (move) changeColumn(card, value);
        else card.color = value;
        render(card, field);
        notice.textContent = card.title + " · " + (move ? t("Moved to") + " · " + value : t("New color") + " · " + t(value));
      };
      picker.append(option);
    }
  };
  return trigger;
}

picker.onkeydown = event => {
  const step = picker.classList.contains("destinations") ? 1 : 4;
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
  frame.append(title);
  if (list) frame.append(quickControl(card, "column"));
  frame.append(quickControl(card, "color"));
  return frame;
}

function render(changed, field) {
  notice.textContent = "";
  let focusTarget;
  const list = board.view === "list";
  $(".workspace").classList.toggle("list", list);
  for (const button of $("#views").children) button.setAttribute("aria-pressed", button.id === board.view);
  board.column = $("#column").value;
  board.color = $("#color").value;
  $(".color-dot").hidden = !board.color;
  $(".color-dot").className = "color-dot tone-" + board.color.toLowerCase();
  $("#clear").hidden = !board.color && !board.column;
  const container = $("#cards");
  container.replaceChildren();
  container.className = list ? "stack" : "board-scroll";
  const row = element("div", "", "board");
  if (!list) container.append(row);
  let count = 0;
  for (const column of board.columns) {
    if (board.column && column !== board.column) continue;
    const matches = board.cards.filter(card => card.column === column && (!board.color || card.color === board.color));
    count += matches.length;
    const stack = element("div", "", "stack");
    if (!list) {
      const section = element("section", "", "column");
      section.append(element("h2", column + " · " + matches.length), stack);
      row.append(section);
    }
    for (const card of matches) {
      const frame = ticket(card, list);
      (list ? container : stack).append(frame);
      if (card === changed) focusTarget = frame.querySelector(field === "column" ? ".move" : ".color-trigger");
    }
  }
  $("#count").textContent = count ? t("Cards") + " · " + count + " / " + board.cards.length : t("No matching cards");
  save();
  if (changed) (focusTarget || $("#clear")).focus();
}

$("#language").onclick = () => {
  state.lang = state.lang === "en" ? "hu" : "en";
  openBoard(state.index);
};
$("#theme").onclick = () => location.href = root.dataset.theme === "light" ? "dark/task-list.html" : "../task-list.html";
for (const button of $("#views").children) button.onclick = () => { board.view = button.id; render(); };
$("#color").onchange = $("#column").onchange = () => render();
$("#clear").onclick = () => {
  $("#color").value = $("#column").value = "";
  render();
  $("#column").focus();
};

let editing;
function edit(card) {
  editing = card;
  $("#editor-heading").textContent = t(card ? "Edit card" : "New card");
  $("#title").value = card?.title || "";
  $("#destination").value = card?.column || board.column || board.columns[0];
  $("#shade").value = card?.color || board.color || colors[0];
  $("#error").textContent = "";
  $("dialog").showModal();
}
$("#create").onclick = () => edit(null);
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
openBoard(state.index);
