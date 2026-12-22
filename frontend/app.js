const $ = id => document.getElementById(id);
let api;
const kinds = { image: "Image", pdf: "PDF", document: "Document", sheet: "Spreadsheet", slides: "Slides", video: "Video", audio: "Audio", archive: "Archive", installer: "Installer", other: "File" };
const visual = new Set(["png", "jpeg", "gif", "webp", "avif", "bmp", "heic", "heif", "svg", "tiff", "ico"]);

let view = { files: [], places: [] };
let folders = [];
let open = null;
let query = "";
let selected = new Set();
let anchor = null;
let tiles = new Map();
let shown = [];
let viewing = null;
let busy = "";
let failure = "";
let extra = [];
let layout = localStorage.getItem("layout") === "list" ? "list" : "icons";

const files = n => n === 1 ? "1 file" : `${n.toLocaleString()} files`;
const copies = n => n === 1 ? "1 copy" : `${n.toLocaleString()} copies`;
const label = format => format ? format.toUpperCase() : "No format";
const baseName = path => path.split(/[\\/]/).filter(Boolean).pop() || path;
const total = list => list.reduce((sum, file) => sum + file.size, 0);
const previewURL = file => `/preview/${encodeURIComponent(file.name)}?v=${file.modified}`;

function size(bytes) {
  if (bytes < 1000) return `${bytes} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let i = -1;
  do { bytes /= 1000; i++; } while (bytes >= 999.5 && i < units.length - 1);
  return `${bytes < 10 ? bytes.toFixed(1) : Math.round(bytes)} ${units[i]}`;
}

function day(time) {
  return new Date(time).toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });
}

function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key.startsWith("aria-") || key === "style") node.setAttribute(key, value);
    else node[key] = value;
  }
  node.append(...children);
  return node;
}

function icon(name, className = "") {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
  use.setAttribute("href", `#i-${name}`);
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("class", className);
  svg.append(use);
  return svg;
}

function page(file, large) {
  return el("div", { className: large ? "page large" : "page", style: `--kind: var(--${file.kind})` }, el("span", { textContent: file.format ? file.format.toUpperCase() : "FILE" }));
}

function picture(file, fallback) {
  const img = el("img", { src: previewURL(file), alt: "", loading: "lazy", decoding: "async", draggable: false });
  img.onerror = () => img.replaceWith(fallback());
  return img;
}

function group() {
  const map = new Map();
  view.files.filter(file => !file.copiedTo.length).forEach(file => {
    if (!map.has(file.format)) map.set(file.format, { format: file.format, kind: file.kind, files: [] });
    map.get(file.format).files.push(file);
  });
  folders = [...map.values()].sort((a, b) => (a.format === "") - (b.format === "") || b.files.length - a.files.length || a.format.localeCompare(b.format));
}

function drawNav() {
  const item = (id, name, count, mark) => {
    const button = el("button", { onclick: () => visit(id) }, mark, el("span", { textContent: name }), el("small", { textContent: count.toLocaleString() }));
    if (open === id) button.setAttribute("aria-current", "page");
    return button;
  };
  $("nav").replaceChildren(item(null, "Downloads", view.files.length, icon("download")));
  if (!folders.length) return;
  $("nav").append(el("h2", { textContent: "Virtual folders" }));
  folders.forEach(folder => {
    const mark = icon("folder", "folder");
    mark.style.setProperty("--kind", `var(--${folder.kind})`);
    $("nav").append(item(folder.format, label(folder.format), folder.files.length, mark));
  });
}

function folderCard(folder) {
  const art = el("div", { className: "art" }, el("div", { className: "back" }));
  folder.files.slice(0, 2).forEach(file => {
    const lines = () => el("div", {}, el("i"), el("i"), el("i"));
    art.append(el("div", { className: "sheet" }, visual.has(file.format) ? picture(file, lines) : lines()));
  });
  art.append(el("div", { className: "front", textContent: folder.format ? `.${folder.format}` : "" }));
  return el("button", { className: "case", style: `--kind: var(--${folder.kind})`, onclick: () => visit(folder.format) },
    art, el("b", { textContent: label(folder.format) }), el("small", { textContent: `${files(folder.files.length)}, ${size(total(folder.files))}` }));
}

function tile(file) {
  const thumb = el("div", { className: "thumb" }, visual.has(file.format) ? picture(file, () => page(file)) : page(file));
  const places = [...new Set(file.copiedTo.map(baseName))];
  const details = [
    el("span", { className: "copied", textContent: places.length ? `Copied to ${places.join(", ")}` : "" }),
    el("span", { className: "date", textContent: day(file.modified) }),
    el("span", { className: "size", textContent: size(file.size) }),
  ];
  const pick = el("button", { className: "pick", draggable: true, title: file.name }, thumb, el("span", { className: "name" }, el("span", { textContent: file.name })), ...details);
  pick.onclick = event => choose(file.name, event.shiftKey);
  pick.ondblclick = () => look(file.name);
  pick.onkeydown = event => { if (event.key === "Enter") { event.preventDefault(); look(file.name); } };
  pick.ondragstart = event => {
    if (!selected.has(file.name)) { selected = new Set([file.name]); anchor = file.name; mark(); }
    event.dataTransfer.effectAllowed = "copy";
    event.dataTransfer.setData("text/plain", copies(selected.size));
    document.body.classList.add("dragging");
  };
  pick.ondragend = () => document.body.classList.remove("dragging");
  tiles.set(file.name, pick);
  return el("div", { className: "file" }, pick, el("span", { className: "tick" }, icon("check")),
    el("button", { className: "look", title: "Preview", "aria-label": `Preview ${file.name}`, onclick: () => look(file.name) }, icon("eye")));
}

function empty(title, text) {
  return el("div", { className: "empty" }, el("b", { textContent: title }), el("span", { textContent: text }));
}

function draw() {
  const words = query.trim().toLowerCase();
  const source = open === null ? view.files : (folders.find(f => f.format === open)?.files || []);
  shown = words ? source.filter(file => file.name.toLowerCase().includes(words)) : source;
  tiles = new Map();
  drawNav();
  $("home").hidden = open === null;
  $("as-icons").setAttribute("aria-pressed", layout === "icons");
  $("as-list").setAttribute("aria-pressed", layout === "list");
  $("title").textContent = open === null ? "Downloads" : `${label(open)} files`;
  $("subtitle").textContent = shown.length ? `${files(shown.length)}, ${size(total(shown))}` : "";
  const parts = [];
  if (failure) parts.push(empty("Can't open Downloads", failure));
  else if (!view.files.length) parts.push(empty("Downloads is empty", "Files you download will show up here."));
  else if (!source.length) parts.push(empty(`No ${label(open)} files left to sort`, "Go back to Downloads to see all your files."));
  else if (!shown.length) parts.push(empty("No matching files", `Nothing here has “${query.trim()}” in its name.`));
  else {
    if (open === null && !words && folders.length) parts.push(el("div", { className: "folders" }, ...folders.map(folderCard)), el("h2", { textContent: "All files" }));
    parts.push(el("div", { className: `files ${layout}` }, ...shown.map(tile)));
  }
  $("content").replaceChildren(...parts);
  mark();
}

function mark() {
  tiles.forEach((pick, name) => pick.setAttribute("aria-pressed", selected.has(name)));
  const n = selected.size;
  const everything = shown.length > 0 && shown.every(file => selected.has(file.name));
  $("all").textContent = everything ? "Clear selection" : "Select all";
  $("all").disabled = !shown.length;
  $("picked").textContent = busy || (n ? `${files(n)} selected` : "Nothing selected");
  $("hint").textContent = n ? "Copy or delete" : "Click files to select them";
  $("dock").classList.toggle("ready", n > 0 && !busy);
  document.querySelectorAll("#places .place").forEach(button => button.disabled = Boolean(busy) || !n);
  $("delete").disabled = Boolean(busy) || !n;
  $("viewer-delete").disabled = Boolean(busy);
  document.querySelectorAll("#viewer .place").forEach(button => button.disabled = Boolean(busy));
}

function choose(name, range) {
  if (range && anchor !== null) {
    const from = shown.findIndex(file => file.name === anchor);
    const to = shown.findIndex(file => file.name === name);
    if (from >= 0) shown.slice(Math.min(from, to), Math.max(from, to) + 1).forEach(file => selected.add(file.name));
  } else {
    selected.has(name) ? selected.delete(name) : selected.add(name);
    anchor = name;
  }
  mark();
}

function visit(format) {
  open = format;
  query = $("search").value = "";
  selected.clear();
  anchor = null;
  draw();
  $("content").scrollTop = 0;
}

function drawPlaces(box, names) {
  const button = (place, mark, action) => {
    const node = el("button", { className: "place", title: place.path || "", onclick: action }, mark, el("span", { textContent: place.name }));
    node.ondragover = event => { event.preventDefault(); event.dataTransfer.dropEffect = "copy"; node.classList.add("over"); };
    node.ondragleave = () => node.classList.remove("over");
    node.ondrop = event => { event.preventDefault(); node.classList.remove("over"); document.body.classList.remove("dragging"); action(); };
    return node;
  };
  const known = { Videos: "Movies" };
  box.replaceChildren(
    ...view.places.map(place => button(place, icon(known[place.name] || place.name), () => send(names(), place.path))),
    ...extra.map(path => button({ name: baseName(path), path }, icon("folder"), () => send(names(), path))),
    button({ name: "Other…" }, icon("folder"), async () => {
      const list = names();
      const path = await api.ChooseFolder().catch(error => { toast(String(error)); return ""; });
      if (path && await send(list, path) && !view.places.some(place => place.path === path)) {
        extra = [path, ...extra.filter(old => old !== path)].slice(0, 2);
        allPlaces();
      }
    }));
}

function allPlaces() {
  drawPlaces($("places"), () => [...selected]);
  drawPlaces($("viewer-places"), () => viewing ? [viewing] : []);
  mark();
}

let toastTimer;
function toast(text, { problems = [], undo = 0 } = {}) {
  clearTimeout(toastTimer);
  const body = el("div", {}, text);
  if (problems.length) body.append(el("ul", {}, ...problems.map(p => el("li", { textContent: `${p.name}: ${p.reason}` }))));
  $("toast").replaceChildren(body);
  if (undo) $("toast").append(el("button", { textContent: "Undo", onclick: () => takeBack(undo) }));
  $("toast").append(el("button", { textContent: "Close", onclick: () => $("toast").hidden = true }));
  (viewing ? document.querySelector(".viewer-dock") : $("dock")).append($("toast"));
  $("toast").hidden = true;
  void $("toast").offsetWidth;
  $("toast").hidden = false;
  if (!problems.length) toastTimer = setTimeout(() => $("toast").hidden = true, 12000);
}

async function work(action, doing = "Copying…") {
  if (busy) return false;
  busy = doing;
  mark();
  let worked = true;
  try {
    await action();
  } catch (error) {
    worked = false;
    toast(String(error));
    $("viewer-hint").textContent = String(error);
  }
  busy = "";
  await load();
  return worked;
}

async function send(names, folder) {
  if (!names.length) return false;
  const at = shown.findIndex(file => file.name === viewing);
  const worked = await work(async () => {
    const result = await api.Copy(names, folder);
    const place = baseName(folder);
    const parts = [];
    if (result.copied) parts.push(`${copies(result.copied)} saved in ${place}.`);
    if (result.already) parts.push(`${files(result.already)} already in ${place}.`);
    if (result.problems.length) parts.push(`${files(result.problems.length)} could not be copied:`);
    toast(parts.join(" "), { problems: result.problems, undo: result.copied ? result.id : 0 });
    $("viewer-hint").textContent = result.problems.length ? result.problems[0].reason : result.copied ? `Copied to ${place}` : `Already in ${place}`;
    if (!viewing) selected.clear();
  });
  moveOn(at);
  return worked;
}

function moveOn(at) {
  if (!viewing || shown.some(file => file.name === viewing)) return;
  const next = shown[at] || shown[at - 1];
  next ? look(next.name) : $("viewer").close();
}

function ask(names) {
  if (busy || !names.length || $("confirm").open) return;
  const copied = view.files.some(file => names.includes(file.name) && file.copiedTo.length);
  $("confirm-title").textContent = names.length === 1 ? `Delete “${names[0]}”?` : `Delete ${files(names.length)}?`;
  $("confirm-text").textContent = `${names.length === 1 ? "It moves" : "They move"} from Downloads to the ${view.trash}, so you can still get ${names.length === 1 ? "it" : "them"} back until you empty it.${copied ? " Copies you saved in other folders stay there." : ""}`;
  $("confirm-yes").textContent = `Move to ${view.trash}`;
  $("confirm").returnValue = "";
  $("confirm").onclose = () => { if ($("confirm").returnValue === "yes") remove(names); };
  $("confirm").showModal();
}

async function remove(names) {
  const at = shown.findIndex(file => file.name === viewing);
  await work(async () => {
    const result = await api.Delete(names);
    const parts = [];
    if (result.deleted) parts.push(`${files(result.deleted)} moved to the ${view.trash}.`);
    if (result.problems.length) parts.push(`${files(result.problems.length)} could not be deleted:`);
    toast(parts.join(" "), { problems: result.problems });
  }, "Deleting…");
  moveOn(at);
}

function takeBack(id) {
  work(async () => {
    const result = await api.Undo(id);
    const text = result.copied ? `Undone. ${copies(result.copied)} removed; the originals are still in Downloads.` : result.problems.length ? "Nothing was removed." : "Those copies were already gone.";
    toast(text, { problems: result.problems });
  });
}

function look(name) {
  const file = shown.find(f => f.name === name);
  if (!file) return;
  viewing = name;
  $("viewer-name").textContent = name;
  $("viewer-info").textContent = `${kinds[file.kind]}, ${size(file.size)}, ${day(file.modified)}`;
  $("viewer-hint").textContent = file.copiedTo.length ? `Copied to ${[...new Set(file.copiedTo.map(baseName))].join(", ")}` : "Copy to";
  const plain = () => page(file, true);
  $("viewer-file").replaceChildren(visual.has(file.format) ? picture(file, plain) : file.format === "pdf" ? el("iframe", { src: previewURL(file), title: name }) : plain());
  const at = shown.indexOf(file);
  $("previous").disabled = at === 0;
  $("next").disabled = at === shown.length - 1;
  if (!$("viewer").open) $("viewer").showModal();
}

function step(by) {
  const next = shown[shown.findIndex(file => file.name === viewing) + by];
  if (next) look(next.name);
}

async function load() {
  try {
    view = await api.Load();
    failure = "";
  } catch (error) {
    view = { ...view, files: [] };
    failure = String(error);
  }
  document.body.classList.toggle("darwin", view.system === "darwin");
  $("reveal").textContent = `Show in ${view.fileManager || "folder"}`;
  const names = new Set(view.files.map(file => file.name));
  selected = new Set([...selected].filter(name => names.has(name)));
  group();
  const top = $("content").scrollTop;
  draw();
  $("content").scrollTop = top;
  allPlaces();
}

$("search").oninput = event => { query = event.target.value; selected.clear(); draw(); };
$("all").onclick = () => {
  const everything = shown.every(file => selected.has(file.name));
  selected = new Set(everything ? [] : shown.map(file => file.name));
  mark();
};
const arrange = to => { layout = to; localStorage.setItem("layout", to); draw(); };
$("as-icons").onclick = () => arrange("icons");
$("as-list").onclick = () => arrange("list");
$("home").onclick = () => visit(null);
$("previous").onclick = () => step(-1);
$("next").onclick = () => step(1);
$("delete").onclick = () => ask([...selected]);
$("viewer-delete").onclick = () => ask([viewing]);
$("close").onclick = () => $("viewer").close();
$("reveal").onclick = () => api.Reveal(viewing).catch(error => $("viewer-hint").textContent = String(error));
$("viewer").onclick = event => { if (event.target === $("viewer")) $("viewer").close(); };
$("viewer").onclose = () => {
  const pick = tiles.get(viewing);
  viewing = null;
  $("viewer-file").replaceChildren();
  $("dock").append($("toast"));
  if (pick) pick.focus();
};
document.onkeydown = event => {
  if ($("confirm").open) return;
  if (event.target !== $("search") && (event.key === "Delete" || event.key === "Backspace" && event.metaKey)) {
    event.preventDefault();
    ask(viewing ? [viewing] : [...selected]);
    return;
  }
  if ($("viewer").open) {
    if (event.key === "ArrowLeft") step(-1);
    if (event.key === "ArrowRight") step(1);
    return;
  }
  const command = event.metaKey || event.ctrlKey;
  if (command && event.key === "f") { event.preventDefault(); $("search").focus(); }
  if (command && event.key === "a" && event.target !== $("search")) { event.preventDefault(); selected = new Set(shown.map(file => file.name)); mark(); }
  if (event.key === "Escape") { selected.clear(); mark(); }
};
window.onfocus = () => { if (api && !busy && !viewing && !$("confirm").open) load(); };
function start() {
  api = window.go?.main?.App;
  api ? load() : setTimeout(start, 50);
}
start();
