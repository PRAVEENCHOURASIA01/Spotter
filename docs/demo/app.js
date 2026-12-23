const $ = id => document.getElementById(id);
let api;
const kinds = {
  image: ["Image", "Images"], pdf: ["PDF", "PDFs"], document: ["Document", "Documents"], sheet: ["Spreadsheet", "Spreadsheets"],
  slides: ["Presentation", "Presentations"], video: ["Video", "Videos"], audio: ["Audio", "Audio"], archive: ["Zip file", "Zip files"],
  installer: ["App", "Apps"], folder: ["Folder", "Folders"], other: ["File", "Other files"],
};
const pages = { recent: "Recent files", browse: "", automatic: "Automatic tidying", cleanup: "Clean up", duplicates: "Duplicates", tools: "PDF tools", support: "Support this app" };
// The UPI ID that support goes to. While it is empty, the app never mentions support.
const upi = "9301650119@ybl";
const amounts = [["50", "₹50"], ["100", "₹100"], ["500", "₹500"], ["any", "Any amount"]];
const visual = new Set(["png", "jpeg", "gif", "webp", "avif", "bmp", "heic", "heif", "svg", "tiff", "ico"]);
const orders = {
  new: (a, b) => b.modified - a.modified,
  old: (a, b) => a.modified - b.modified,
  large: (a, b) => b.size - a.size,
  small: (a, b) => (a.size < 0) - (b.size < 0) || a.size - b.size,
  name: (a, b) => a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: "base" }),
};

let view = { files: [], places: [], folders: [] };
let byName = new Map();
let folders = [];
let twins = null;
let clean = null;
let auto = null;
// Both count up, so an answer that was asked for before the latest change or reload can be thrown away.
let edits = 0;
let loads = 0;
let offer = null;
let thanks = null;
let amount = "any";
let open = "recent";
let query = "";
let selected = new Set();
let anchor = null;
let tiles = new Map();
let shown = [];
let viewing = null;
let busy = "";
let failure = "";
let extra = [];
let lastMove = 0;
let pressed = false;
let layout = localStorage.getItem("layout") === "list" ? "list" : "icons";
let order = orders[localStorage.getItem("order")] ? localStorage.getItem("order") : "new";

const isFolder = name => byName.get(name)?.folder;
const files = (n, names = []) => `${n.toLocaleString()} ${names.some(isFolder) ? "item" : "file"}${n === 1 ? "" : "s"}`;
const copies = n => n === 1 ? "1 extra copy" : `${n.toLocaleString()} extra copies`;
const baseName = path => path.split(/[\\/]/).filter(Boolean).pop() || path;
const total = list => list.reduce((sum, file) => sum + Math.max(file.size, 0), 0);
const isPath = id => /^([/\\]|[A-Za-z]:)/.test(id);
let previewURL = file => isPath(file.id) ? `preview/file.${file.format}?path=${encodeURIComponent(file.id)}&v=${file.modified}` : `preview/${encodeURIComponent(file.id)}?v=${file.modified}`;
const drawable = file => visual.has(file.format) && !file.cloud;

// Adding up every folder that a search finds would take too long, so those show no size.
const unknown = -2;

function size(bytes) {
  if (bytes < 0) return bytes === unknown ? "" : "…";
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
    if (key.startsWith("aria-") || key === "style" || key === "role") node.setAttribute(key, value);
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
  if (file.kind === "folder") return el("div", { className: large ? "dir large" : "dir" });
  return el("div", { className: large ? "page large" : "page", style: `--kind: var(--${file.kind})` }, el("span", { textContent: file.format ? file.format.toUpperCase() : "FILE" }));
}

// A decoded 12-megapixel photo takes about 50 MB, so tiles show small versions, made one at a time as they scroll into view.
const thumbs = new Map();
let queue = [];
let shrinking = false;
const watcher = new IntersectionObserver(entries => {
  entries.filter(entry => entry.isIntersecting).forEach(entry => { watcher.unobserve(entry.target); queue.push(entry.target); });
  shrink();
}, { root: $("content"), rootMargin: "200px" });

function picture(file, fallback) {
  const url = previewURL(file);
  if (thumbs.get(url) === "") return fallback();
  const img = el("img", { alt: "", draggable: false, onerror: () => img.replaceWith(fallback()) });
  if (file.format === "svg") img.src = url;
  else if (thumbs.has(url)) img.src = thumbs.get(url);
  else { img.dataset.full = url; watcher.observe(img); }
  return img;
}

async function shrink() {
  if (shrinking) return;
  shrinking = true;
  for (let img; img = queue.shift();) {
    if (!img.isConnected) continue;
    const url = img.dataset.full;
    if (!thumbs.has(url)) thumbs.set(url, await smaller(url).catch(() => ""));
    thumbs.get(url) ? img.src = thumbs.get(url) : img.onerror();
  }
  shrinking = false;
}

async function smaller(url) {
  const full = new Image();
  full.src = url;
  await full.decode();
  const scale = Math.min(1, 360 / Math.max(full.naturalWidth, full.naturalHeight));
  const canvas = el("canvas", { width: Math.max(1, Math.round(full.naturalWidth * scale)), height: Math.max(1, Math.round(full.naturalHeight * scale)) });
  canvas.getContext("2d").drawImage(full, 0, 0, canvas.width, canvas.height);
  full.src = "";
  const blob = await new Promise(done => canvas.toBlob(done, /\.(jpe?g|heic|heif)\?/i.test(url) ? "image/jpeg" : "image/png", .85));
  return URL.createObjectURL(blob);
}

function forgetOldThumbs() {
  const current = new Set([...byName.values(), ...brought].map(previewURL));
  thumbs.forEach((small, url) => {
    if (current.has(url) || url.startsWith("preview/elsewhere")) return;
    URL.revokeObjectURL(small);
    thumbs.delete(url);
  });
}

function group() {
  byName = new Map([...view.files, ...(here?.files || []), ...(found?.files || [])].map(file => [file.id, file]));
  folders = Object.keys(kinds).map(kind => ({ kind, files: view.files.filter(file => file.kind === kind) })).filter(folder => folder.files.length);
  if (order === "large") folders.sort((a, b) => total(b.files) - total(a.files));
}

const present = names => names.map(name => byName.get(name)).filter(Boolean);
const pairs = () => (twins || []).map(present).filter(list => list.length > 1);
const extras = () => pairs().flatMap(list => list.slice(1).map(file => file.id));

const sections = () => clean ? [
  { id: "copies", name: "Extra copies", why: "They have the same name and exactly the same content as a file you keep.", files: clean.copies.map(present).flatMap(list => list.slice(1)) },
  { id: "installers", name: "Old installers", why: "They have been here for more than two weeks. An app keeps working without its installer.", files: present(clean.installers) },
  { id: "big", name: "Big files you may have forgotten", why: "They are over 100 MB and nothing changed in them for three months. They are not ticked, because only you know if you still need them.", files: present(clean.big) },
].filter(section => section.files.length) : [];
const safe = () => sections().filter(section => section.id !== "big").flatMap(section => section.files.map(file => file.id));

function drawNav() {
  const item = (id, name, count, mark, path) => {
    const button = el("button", { onclick: () => visit(id, { path }), title: path || "" }, mark, el("span", { textContent: name }), el("small", { textContent: count === null ? "" : count.toLocaleString() }));
    if (path ? path === top : open === id) button.setAttribute("aria-current", "page");
    if (path || id === null) dropHere(button, path || view.folders[0]?.path);
    return button;
  };
  // In a folder inside another one, the closest folder of the sidebar is lit.
  const top = open === "browse" ? here.trail[0]?.path || here.path : "";
  const downloads = item(null, "Downloads", view.files.length, icon("download"));
  if (top && top === view.folders[0]?.path) downloads.setAttribute("aria-current", "page");
  $("nav").replaceChildren(item("recent", pages.recent, null, icon("clock")), downloads,
    el("h2", {}, el("span", { textContent: "Folders" }), el("button", { className: "add", title: "Add a folder", "aria-label": "Add a folder", onclick: addFolder }, icon("plus"))),
    ...view.folders.slice(1).map(place => {
      const button = item("browse", place.name, null, icon(place.added ? "folder" : placeIcons[place.name] || place.name), place.path);
      if (!place.added) return button;
      return el("div", { className: "added" }, button, el("button", { className: "remove", title: "Take off the sidebar", "aria-label": `Take ${place.name} off the sidebar`, onclick: () => removeFolder(place) }, icon("close")));
    }),
    el("h2", { textContent: "Tools" }),
    item("automatic", pages.automatic, null, icon("auto")), item("cleanup", pages.cleanup, null, icon("clean")), item("duplicates", "Duplicates", twins && extras().length, icon("copies")), item("tools", pages.tools, null, icon("pdf")));
  $("support").hidden = !upi || view.store;
  open === "support" ? $("support").setAttribute("aria-current", "page") : $("support").removeAttribute("aria-current");
  if (!folders.length) return;
  $("nav").append(el("h2", { textContent: "Virtual folders" }));
  folders.forEach(folder => {
    const mark = icon("folder", "folder");
    mark.style.setProperty("--kind", `var(--${folder.kind})`);
    $("nav").append(item(folder.kind, kinds[folder.kind][1], folder.files.length, mark));
  });
}

function folderCard(folder) {
  const art = el("div", { className: "art" }, el("div", { className: "back" }));
  folder.files.slice(0, 2).forEach(file => {
    const lines = () => el("div", {}, el("i"), el("i"), el("i"));
    art.append(el("div", { className: "sheet" }, drawable(file) ? picture(file, lines) : lines()));
  });
  const formats = [...new Set(folder.files.map(file => file.format).filter(Boolean))];
  art.append(el("div", { className: "front" }, el("span", { textContent: formats.slice(0, 2).map(format => format.toUpperCase()).join(", ") + (formats.length > 2 ? "…" : "") })));
  return el("button", { className: "case", style: `--kind: var(--${folder.kind})`, onclick: () => visit(folder.kind) },
    art, el("b", { textContent: kinds[folder.kind][1] }), el("small", { textContent: `${files(folder.files.length, folder.files.map(file => file.id))}, ${size(total(folder.files))}` }));
}

function tile(file, note = "", where = "") {
  const thumb = el("div", { className: "thumb" }, drawable(file) ? picture(file, () => page(file)) : page(file));
  const details = [
    el("span", { className: where ? "note where" : "note", textContent: note || where, title: where }),
    el("span", { className: "date", textContent: day(file.modified) }),
    el("span", { className: "size", textContent: size(file.size) }),
  ];
  const pick = el("button", { className: "pick", draggable: true, title: file.name }, thumb, el("span", { className: "name" }, el("span", { textContent: file.name })), ...details);
  pick.onclick = event => choose(file.id, event.shiftKey);
  pick.ondblclick = () => openFile(file);
  pick.oncontextmenu = event => { event.preventDefault(); showMenu(file, event.clientX, event.clientY); };
  pick.onkeydown = event => {
    if (event.key === "Enter") { event.preventDefault(); openFile(file); }
    if (event.key === "F2") { event.preventDefault(); rename(file); }
    if (event.key.startsWith("Arrow") && !event.metaKey && !event.altKey) { event.preventDefault(); walk(pick, event.key); }
  };
  pick.ondragstart = event => {
    if (!selected.has(file.id)) { selected = new Set([file.id]); anchor = file.id; mark(); }
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", files(selected.size, [...selected]));
    document.body.classList.add("dragging");
  };
  pick.ondragend = () => document.body.classList.remove("dragging");
  tiles.set(file.id, pick);
  return el("div", { className: "file" }, pick, el("span", { className: "tick" }, icon("check")),
    el("button", { className: "look", title: "Preview", "aria-label": `Preview ${file.name}`, onclick: () => look(file.id) }, icon("eye")));
}

function empty(title, text, ...buttons) {
  return el("div", { className: "empty" }, el("b", { textContent: title }), el("span", { textContent: text }), buttons.length ? el("div", { className: "row" }, ...buttons) : "");
}

function twinGroup(list) {
  return el("section", { className: "twins" },
    el("h2", {}, el("span", { textContent: list[0].name }), el("small", { textContent: `${list.length} copies, ${size(list[0].size)} each` })),
    el("div", { className: `files ${layout}` }, ...list.map((file, i) => tile(file, i ? "Extra copy" : "Keep this one"))));
}

function draw() {
  const words = query.trim().toLowerCase();
  const matches = file => file.name.toLowerCase().includes(words);
  const duplicates = open === "duplicates";
  const cleanup = open === "cleanup";
  const pdf = open === "tools";
  const choosingFiles = pdf && job?.tool && job.stage === "choose" && options().length > 0;
  const browsing = open === "browse";
  const plain = open === "automatic" || open === "support" || pdf;
  const groups = duplicates ? pairs().filter(list => list.some(matches)) : [];
  const source = plain ? [] : open === "recent" ? found?.files || [] : browsing ? here.files || [] : cleanup ? sections().flatMap(section => section.files) : duplicates ? pairs().flat() : open === null ? view.files : view.files.filter(file => file.kind === open);
  shown = duplicates ? groups.flat() : cleanup || open === "recent" ? source : source.filter(matches).sort(orders[order]);
  if (browsing) shown.sort((a, b) => (b.kind === "folder") - (a.kind === "folder"));
  const visible = new Set(shown.map(file => file.id));
  selected = new Set([...selected].filter(name => visible.has(name)));
  tiles = new Map();
  queue = [];
  watcher.disconnect();
  drawNav();
  $("home").hidden = !past.length && !(pdf && job);
  $("sorting").hidden = open in pages && !choosingFiles && !browsing;
  $("types").hidden = $("times").hidden = open !== "recent";
  $("types").classList.toggle("on", $("type").value !== "");
  $("times").classList.toggle("on", $("time").value !== "");
  $("searching").classList.toggle("wide", open === "recent");
  $("search").placeholder = open === "recent" ? "Search all your files" : browsing ? "Search this folder" : "Search files";
  $("layouts").hidden = plain;
  $("searching").hidden = (plain || cleanup) && !choosingFiles;
  $("all").hidden = plain || cleanup || open === "recent";
  $("dock").classList.toggle("bare", plain);
  $("sort").value = order;
  $("as-icons").setAttribute("aria-pressed", layout === "icons");
  $("as-list").setAttribute("aria-pressed", layout === "list");
  $("title").textContent = open === null ? "Downloads" : browsing ? baseName(here.path) : open === "recent" && searching() ? "Search" : pdf ? pdfTitle() : pages[open] || kinds[open][1];
  const spare = extras();
  const freed = size(total(spare.map(name => byName.get(name))));
  $("subtitle").textContent = duplicates ? (spare.length ? `${copies(spare.length)}, ${freed}` : "") : open === "recent" ? foundText() : shown.length ? `${files(shown.length, shown.map(file => file.id))}, ${size(total(shown))}` : "";
  if (browsing) drawTrail();
  const parts = [];
  if (open === "automatic") parts.push(...automaticPage());
  else if (open === "support") parts.push(supportPage());
  else if (pdf) parts.push(...pdfPage());
  else if (open === "recent") parts.push(...recentPage());
  else if (browsing && !source.length) parts.push(hereEmpty());
  else if (failure && !browsing) parts.push(empty("Can't open Downloads", failure));
  else if (duplicates && !twins) parts.push(empty("Looking for duplicates…", "Comparing the names and what is inside each file."));
  else if (duplicates && !source.length) parts.push(empty("No duplicates", "No file in Downloads has an extra copy."));
  else if (cleanup && !clean) parts.push(empty("Looking through Downloads…", "Comparing files and checking how old they are."));
  else if (cleanup && !source.length) parts.push(empty("Nothing to clean up", "Downloads has no extra copies, old installers or big forgotten files."));
  else if (cleanup) parts.push(...cleanupPage());
  else if (!browsing && !view.files.length) parts.push(empty("Downloads is empty", "Files you download will show up here."));
  else if (!source.length) parts.push(empty(`No ${kinds[open][1].toLowerCase()} left to sort`, "Go back to Downloads to see the rest."));
  else if (!shown.length) parts.push(empty("No matching files", `Nothing here has “${query.trim()}” in its name.`, el("button", { className: "quiet strong", textContent: "Search all your files", onclick: () => visit("recent", { words: query }) })));
  else if (duplicates) {
    if (!words) parts.push(el("div", { className: "summary" },
      el("p", { textContent: `${spare.length === 1 ? "This file has" : "These files have"} the same name and exactly the same content as one you keep. Removing ${spare.length === 1 ? "it" : "them"} frees ${freed} once you empty the ${view.trash}.` }),
      el("button", { className: "delete strong", onclick: () => ask(extras()) }, icon("trash"), el("span", { textContent: `Remove ${copies(spare.length)}` }))));
    parts.push(...groups.map(twinGroup));
  } else {
    if (open === null && !words && upi && thanks?.ask) parts.push(supportCard());
    if (open === null && !words) parts.push(el("div", { className: "folders" }, ...folders.map(folderCard)), el("h2", { textContent: "All files" }));
    parts.push(el("div", { className: `files ${layout}` }, ...shown.map(file => tile(file))));
  }
  // Putting the same page back would make its pictures load again and lose the cursor.
  if (parts[0] !== $("content").firstChild) $("content").replaceChildren(...parts);
  mark();
}

const selectable = () => open === "cleanup" ? safe() : open === "duplicates" ? extras().filter(name => tiles.has(name)) : shown.map(file => file.id);

function mark() {
  tiles.forEach((pick, name) => pick.setAttribute("aria-pressed", selected.has(name)));
  const n = selected.size;
  const pool = selectable();
  const everything = pool.length > 0 && pool.every(name => selected.has(name));
  $("all").textContent = everything ? "Clear selection" : open === "duplicates" ? "Select extras" : "Select all";
  $("all").disabled = !pool.length;
  $("picked").textContent = busy || (n ? `${files(n, [...selected])} selected` : "Nothing selected");
  $("hint").textContent = n ? size(total([...selected].map(name => byName.get(name)))) : "Click files to select them";
  $("dock").classList.toggle("ready", n > 0 && !busy);
  $("to-pdf").hidden = !canStart([...selected].map(name => byName.get(name)));
  $("to-pdf").disabled = Boolean(busy);
  document.querySelectorAll("#places .place").forEach(button => button.disabled = Boolean(busy) || !n);
  $("delete").disabled = Boolean(busy) || !n;
  $("viewer-delete").disabled = Boolean(busy);
  document.querySelectorAll("#viewer .place").forEach(button => button.disabled = Boolean(busy));
  if (open === "cleanup") markCleanup();
}

function choose(name, range) {
  if (range && anchor !== null) {
    const from = shown.findIndex(file => file.id === anchor);
    const to = shown.findIndex(file => file.id === name);
    if (from >= 0) shown.slice(Math.min(from, to), Math.max(from, to) + 1).forEach(file => selected.add(file.id));
  } else {
    selected.has(name) ? selected.delete(name) : selected.add(name);
    anchor = name;
  }
  mark();
}

function visit(place, { path = null, words = "", back = false } = {}) {
  const same = open === place && (place !== "browse" || here?.path === path);
  if (!back && !same) past = [...past.slice(-49), { place: open, path: here?.path, words: query }];
  leavePDF();
  open = place;
  if (place !== "browse") here = null;
  else if (!same) here = { path, files: null, trail: [], problem: "" };
  if (place !== "recent" || words !== query) found = null;
  query = $("search").value = words;
  selected.clear();
  anchor = null;
  draw();
  $("content").scrollTop = 0;
  offer = null;
  if (open === "duplicates") { selected = new Set(extras()); mark(); findTwins(); }
  if (open === "cleanup") { clean = null; draw(); findMess(); }
  if (open === "automatic") checkAutomatic();
  if (open === "recent") seek();
  if (open === "browse") refreshHere();
  allPlaces();
}

async function findTwins() {
  let found = [];
  try { found = await api.Duplicates(); } catch (error) { toast(String(error)); }
  await released();
  if (open !== "duplicates") return;
  // Only what is new gets ticked, so a file the user unticked stays unticked.
  const known = new Set(extras());
  twins = found;
  draw();
  extras().filter(name => !known.has(name)).forEach(name => selected.add(name));
  mark();
}

async function findMess() {
  let found;
  try { found = await api.Cleanup(); } catch (error) { toast(String(error)); }
  await released();
  if (open !== "cleanup") return;
  const known = new Set(safe());
  clean = found || clean || { copies: [], installers: [], big: [] };
  draw();
  safe().filter(name => !known.has(name)).forEach(name => selected.add(name));
  mark();
}

function cleanupPage() {
  const head = el("div", { className: "summary" },
    el("p", {}, el("b", { id: "free" }), el("span", { id: "free-text" })),
    el("button", { id: "free-now", className: "delete strong", onclick: () => ask([...selected]) }, icon("trash"), el("span")));
  return [head, ...sections().map(section => {
    const all = el("button", { className: "link", onclick: () => {
      const every = section.files.every(file => selected.has(file.id));
      section.files.forEach(file => every ? selected.delete(file.id) : selected.add(file.id));
      mark();
    } });
    all.dataset.section = section.id;
    return el("section", { className: "twins" },
      el("h2", {}, el("span", { textContent: section.name }), el("small", { textContent: `${files(section.files.length)}, ${size(total(section.files))}` }), all),
      el("p", { className: "why", textContent: section.why }),
      el("div", { className: `files ${layout}` }, ...section.files.map(file => tile(file))));
  })];
}

function markCleanup() {
  if (!$("free")) return;
  const n = selected.size;
  $("free").textContent = n ? `You can free ${size(total(present([...selected])))}` : "Nothing is ticked";
  $("free-text").textContent = n ? `The space is free once you empty the ${view.trash}. Until then you can get everything back.` : "Tick the files you don't need.";
  $("free-now").lastChild.textContent = n ? `Move ${files(n)} to the ${view.trash}` : `Move to the ${view.trash}`;
  $("free-now").disabled = Boolean(busy) || !n;
  sections().forEach(section => {
    const button = document.querySelector(`[data-section=${section.id}]`);
    if (button) button.textContent = section.files.every(file => selected.has(file.id)) ? "Untick all" : "Tick all";
  });
}

const quoted = name => `“${name}”`;
const clock = time => new Date(time).toLocaleString(undefined, { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });
function soon(seconds) {
  if (seconds < 5) return "in a moment";
  if (seconds < 90) return "in about a minute";
  if (seconds < 5400) return `in ${Math.round(seconds / 60)} minutes`;
  return seconds < 129600 ? `in ${Math.round(seconds / 3600)} hours` : `in ${Math.round(seconds / 86400)} days`;
}

// Runs a change on the Automatic page and always shows what is really saved afterwards.
async function change(action) {
  edits++;
  try { await action(); } catch (error) { toast(String(error)); }
  const mine = ++edits;
  const next = await api.Automatic().catch(() => auto);
  if (mine === edits) auto = next;
  if (open === "automatic") redraw();
}

function setRule(kind, choice) {
  offer = null;
  return change(async () => {
    const folder = choice === "other" ? await api.ChooseFolder() : choice;
    if (choice === "other" && !folder) return;
    const here = await api.SetRule(kind, folder);
    if (folder && here.length) offer = { kind, folder, names: here };
  });
}

function ruleRow(kind) {
  const name = kinds[kind][1];
  const folder = auto.rules[kind] || "";
  const known = view.places.some(place => place.path === folder);
  const select = el("select", { "aria-label": `Where new ${name} go`, onchange: event => setRule(kind, event.target.value) },
    el("option", { value: "", textContent: "Stay in Downloads" }),
    ...view.places.map(place => el("option", { value: place.path, textContent: place.name })),
    ...(folder && !known ? [el("option", { value: folder, textContent: baseName(folder), title: folder })] : []),
    el("option", { value: "other", textContent: "Another folder…" }));
  select.value = folder;
  select.dataset.key = `rule-${kind}`;
  const mark = icon("folder", "folder");
  mark.style.setProperty("--kind", `var(--${kind})`);
  const row = el("div", { className: folder ? "rule on" : "rule" }, mark, el("b", { textContent: name }), el("label", { className: "choice" }, select, icon("next")));
  if (auto.trouble[kind]) row.append(el("p", { className: "bad", textContent: `${auto.trouble[kind]} Until then these files stay in Downloads.` }));
  const waiting = offer?.kind === kind ? present(offer.names).map(file => file.id) : [];
  if (waiting.length) {
    const move = el("button", { className: "link", textContent: `Move ${waiting.length === 1 ? "it" : "them"} now`, onclick: () => { const { folder } = offer; offer = null; send(waiting, folder); } });
    row.append(el("p", {}, `${files(waiting.length)} already in Downloads ${waiting.length === 1 ? "stays" : "stay"} there. `, move));
  }
  return row;
}

function toggle(name, on, text, action) {
  const button = el("button", { className: "toggle", role: "switch", "aria-checked": on, "aria-label": name, onclick: action }, el("i"));
  button.dataset.key = "background";
  return el("div", { className: "setting" }, el("div", {}, el("b", { textContent: name }), el("p", { textContent: text })), button);
}

function automaticPage() {
  if (!auto) return [empty("Automatic tidying isn't available", "Its settings could not be read. Close the app and open it again.")];
  const parts = [];
  const on = Object.keys(auto.rules).length > 0;
  if (auto.blocked) parts.push(el("p", { className: "summary bad", textContent: auto.blocked }));
  parts.push(el("div", { className: "summary" }, el("p", {},
    el("b", { textContent: on ? "New downloads move by themselves" : "Choose once, and new downloads move by themselves" }),
    el("span", { textContent: "Files that are already in Downloads stay where they are. Nothing is ever deleted or replaced, and you can undo every move below." }))));
  parts.push(el("div", { className: "rules" }, ...Object.keys(kinds).filter(kind => kind !== "folder" && kind !== "other").map(ruleRow)));
  const wait = el("select", { "aria-label": "How long a new file stays in Downloads first", onchange: event => change(() => api.SetWait(Number(event.target.value))) },
    ...[[60, "1 minute"], [300, "5 minutes"], [3600, "1 hour"], [86400, "1 day"]].map(([value, textContent]) => el("option", { value, textContent })));
  wait.value = auto.wait;
  wait.dataset.key = "wait";
  const state = !auto.background ? "Off. New downloads move only while this window is open."
    : auto.problem || (!on ? "It starts when you choose a folder above."
    : auto.running ? `On. It also starts by itself when you turn on your ${view.system === "darwin" ? "Mac" : "computer"}.` : "Starting…");
  parts.push(el("div", { className: "settings" },
    el("div", { className: "setting" }, el("div", {}, el("b", { textContent: "Leave new files in Downloads for" }), el("p", { textContent: "So you can still open them from your browser first." })), el("label", { className: "choice" }, wait, icon("next"))),
    toggle("Keep tidying when this window is closed", auto.background, state, () => change(() => api.SetBackground(!auto.background)))));
  parts.push(el("div", { id: "activity" }, ...activity()));
  return parts;
}

function entry(item, text, ...buttons) {
  return el("div", { className: "entry" }, page({ kind: item.kind, format: "" }), el("div", {}, el("b", { textContent: item.name, title: item.path || item.name }), el("p", { textContent: text })), ...buttons);
}

function key(button, name) {
  button.dataset.key = name;
  return button;
}

function activity() {
  const parts = [];
  if (auto.waiting.length) {
    parts.push(el("h2", { textContent: "Moving soon" }), el("div", { className: "entries" }, ...auto.waiting.map(item => {
      const to = baseName(item.folder);
      const text = auto.trouble[item.kind] ? `Waits until ${to} is there again` : item.why ? `Not moved yet. ${item.why} Trying again ${soon(item.seconds)}.` : `Goes to ${to} ${soon(item.seconds)}`;
      return entry(item, text,
        key(el("button", { className: "quiet", textContent: "Keep here", "aria-label": `Keep ${item.name} in Downloads`, onclick: () => change(() => api.KeepHere([item.name])) }), `keep-${item.name}`),
        key(el("button", { className: "quiet", textContent: "Move now", "aria-label": `Move ${item.name} now`, onclick: () => send([item.name], item.folder) }), `now-${item.name}`));
    })));
  }
  if (auto.moved.length) {
    parts.push(el("h2", { textContent: "Moved by themselves" }), el("div", { className: "entries" }, ...auto.moved.map(item => {
      const parent = baseName(item.path.replace(/[\\/][^\\/]*$/, ""));
      const landed = baseName(item.path);
      const text = item.undone ? "Back in Downloads" : item.already ? `Stayed in Downloads, because ${parent} already has the same file` : `To ${parent}${landed === item.name ? "" : ` as ${quoted(landed)}`}`;
      const back = item.undone || item.already ? [] : [key(el("button", { className: "quiet", textContent: "Undo", "aria-label": `Bring ${item.name} back`, onclick: () => bringBack([item]) }), `undo-${item.id}`)];
      return entry(item, `${text}, ${clock(item.time)}`, ...back);
    })));
  } else if (Object.keys(auto.rules).length && !auto.waiting.length) parts.push(el("p", { className: "why", textContent: "Files that move will be listed here." }));
  return parts;
}

function bringBack(items) {
  work(async () => {
    const result = await api.UndoAutomatic(items.map(item => item.id));
    const parts = [];
    if (result.moved) parts.push(`${items.length === 1 ? quoted(items[0].name) : files(result.moved)} ${result.moved === 1 ? "is" : "are"} back in Downloads and will stay there.`);
    if (result.problems.length) parts.push(`${files(result.problems.length)} could not be brought back:`);
    toast(parts.join(" ") || "There was nothing to undo.", { problems: result.problems });
  }, "Undoing…");
}

async function checkAutomatic() {
  const before = edits;
  const next = await api.Automatic();
  await released();
  if (before !== edits) return;
  const old = new Set((auto?.moved || []).map(item => item.id));
  const arrived = auto ? next.moved.filter(item => !old.has(item.id) && !item.undone && !item.already) : [];
  if (arrived.length) {
    if (!idle() || choosing()) return;
    await load();
    if ($("toast").hidden) toast(`${arrived.length === 1 ? quoted(arrived[0].name) : files(arrived.length)} moved to ${arrived.length === 1 ? baseName(auto.rules[arrived[0].kind] || "its folder") : "the folders you chose"}.`, { back: arrived });
    return;
  }
  const settled = view => JSON.stringify([view.rules, view.trouble, view.wait, view.background, view.running, view.blocked, view.problem]);
  const changed = !auto || settled(auto) !== settled(next);
  if (changed && choosing()) return;
  auto = next;
  if (open !== "automatic" || !idle()) return;
  const focused = document.activeElement?.dataset?.key;
  if (changed || !$("activity")) redraw();
  else $("activity").replaceChildren(...activity());
  if (focused) document.querySelector(`[data-key="${CSS.escape(focused)}"]`)?.focus();
}

const done = () => [thanks?.sorted ? `sorted ${files(thanks.sorted)}` : "", thanks?.freed >= 1e6 ? `cleared ${size(thanks.freed)}` : ""].filter(Boolean).join(" and ");

function supportCard() {
  return el("div", { className: "summary ask" }, icon("heart"),
    el("p", {}, el("b", { textContent: `Spotter has ${done()} for you` }), el("span", { textContent: "It is free and made by one person. If it helped, you can give something back." })),
    el("button", { className: "quiet", textContent: "Not now", onclick: () => answer(false) }),
    el("button", { className: "quiet strong", textContent: "Support", onclick: async () => { await answer(false); visit("support"); } }));
}

async function answer(paid) {
  await api.AnswerSupport(paid).catch(() => {});
  thanks = await api.Support().catch(() => ({ ...thanks, ask: false }));
  redraw();
}

function supportPage() {
  const did = done();
  const copy = el("button", { className: "link", textContent: "Copy", onclick: async () => {
    try {
      await (window.runtime?.ClipboardSetText ? window.runtime.ClipboardSetText(upi) : navigator.clipboard.writeText(upi));
      copy.textContent = "Copied";
    } catch { toast(`Copying didn't work. The UPI ID is ${upi}`); }
  } });
  return el("div", { className: "support" },
    el("div", {},
      el("h2", { textContent: thanks?.done ? "Thank you for your support" : "Free for everyone, and it stays free" }),
      el("p", { textContent: `${did ? `So far Spotter has ${did} for you. ` : ""}There are no ads, no account and no paid version. I make it on my own, so if it saves you time, you can give back whatever you like. Everything works the same if you don't.` }),
      el("div", { className: "amounts", role: "group", "aria-label": "Amount" }, ...amounts.map(([id, name]) => el("button", { className: "quiet", textContent: name, "aria-pressed": amount === id, onclick: () => { amount = id; redraw(); } }))),
      thanks?.done ? "" : el("button", { className: "link", textContent: "I have paid", onclick: () => answer(true) })),
    el("figure", {}, el("img", { src: `support/${amount}.svg`, alt: `UPI code for ${amounts.find(([id]) => id === amount)[1]}`, draggable: false }),
      el("figcaption", {}, el("b", { textContent: "Scan with any UPI app" }), el("span", {}, `${upi} `, copy))));
}

function drawPlaces(box, names) {
  const button = (place, mark, action) => {
    const node = el("button", { className: "place", title: place.path || "", onclick: action }, mark, el("span", { textContent: place.name }));
    node.ondragover = event => { event.preventDefault(); event.dataTransfer.dropEffect = "move"; node.classList.add("over"); };
    node.ondragleave = () => node.classList.remove("over");
    node.ondrop = event => { event.preventDefault(); node.classList.remove("over"); document.body.classList.remove("dragging"); action(); };
    return node;
  };
  box.replaceChildren(
    ...view.places.filter(place => open !== "browse" || place.path !== here.path).map(place => button(place, icon(placeIcons[place.name] || place.name), () => send(names(), place.path))),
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
function toast(text, { problems = [], undo = 0, back = [] } = {}) {
  clearTimeout(toastTimer);
  const body = el("div", {}, text);
  if (problems.length) body.append(el("ul", {}, ...problems.map(p => el("li", { textContent: `${p.name}: ${p.reason}` }))));
  $("toast").replaceChildren(body);
  if (undo) $("toast").append(el("button", { textContent: "Undo", onclick: () => takeBack(undo) }));
  if (back.length) $("toast").append(el("button", { textContent: "Undo", onclick: () => bringBack(back) }));
  $("toast").append(el("button", { textContent: "Close", onclick: () => $("toast").hidden = true }));
  (viewing ? document.querySelector(".viewer-dock") : $("dock")).append($("toast"));
  $("toast").hidden = true;
  void $("toast").offsetWidth;
  $("toast").hidden = false;
  if (!problems.length) toastTimer = setTimeout(() => $("toast").hidden = true, 12000);
}

async function work(action, doing = "Moving…") {
  if (busy) return false;
  busy = doing;
  mark();
  let worked = true;
  try {
    await action();
  } catch (error) {
    worked = false;
    toast(String(error));
  }
  busy = "";
  await load();
  return worked;
}

async function send(names, folder) {
  if (!names.length) return false;
  const at = shown.findIndex(file => file.id === viewing);
  const worked = await work(async () => {
    const result = await api.Move(names, folder);
    const place = baseName(folder);
    const parts = [];
    if (result.moved) parts.push(`${files(result.moved, names)} moved to ${place}.`);
    if (result.already) parts.push(`${files(result.already)} ${result.already === 1 ? "was" : "were"} already in ${place}, so the extra ${result.already === 1 ? "one" : "ones"} went to the ${view.trash}.`);
    if (result.problems.length) parts.push(`${files(result.problems.length, names)} could not be moved:`);
    if (result.moved || result.already) lastMove = result.id;
    toast(parts.join(" "), { problems: result.problems, undo: result.moved || result.already ? result.id : 0 });
  });
  moveOn(at);
  return worked;
}

function moveOn(at) {
  if (!viewing || shown.some(file => file.id === viewing)) return;
  const next = shown[at] || shown[at - 1];
  next ? look(next.id) : $("viewer").close();
}

function ask(names) {
  if (busy || !names.length || $("confirm").open) return;
  const precious = open === "cleanup" ? names.filter(name => !safe().includes(name)) : [];
  if (open === "cleanup" && !precious.length) return remove(names);
  const lost = open === "duplicates" ? pairs().filter(list => list.every(file => names.includes(file.id))) : [];
  // One identical copy stays in Downloads, so there is nothing to lose and no need to ask.
  if (open === "duplicates" && !lost.length) return remove(names);
  const one = names.length === 1;
  $("confirm-title").textContent = one ? `Delete “${byName.get(names[0])?.name || names[0]}”?` : `Delete ${files(names.length, names)}?`;
  $("confirm-text").textContent = `${precious.length && !one ? `${precious.length === 1 ? `“${precious[0]}” is not a copy or an installer` : `${precious.length} of them are not copies or installers`}, so check that you don't need ${precious.length === 1 ? "it" : "them"}. ` : ""}${lost.length ? `You ticked every copy of “${lost[0][0].name}”, so none will be left. ` : ""}${one ? "It moves" : "They move"} from ${placeOf(names)} to the ${view.trash}, so you can still get ${one ? "it" : "them"} back until you empty it.`;
  $("confirm-yes").textContent = `Move to ${view.trash}`;
  $("confirm").returnValue = "";
  $("confirm").onclose = () => { if ($("confirm").returnValue === "yes") remove(names); };
  $("confirm").showModal();
}

async function remove(names) {
  const at = shown.findIndex(file => file.id === viewing);
  await work(async () => {
    const result = await api.Delete(names);
    const parts = [];
    if (result.deleted) parts.push(`${files(result.deleted, names)} moved to the ${view.trash}.${result.freed >= 1e6 ? ` Empty it to get ${size(result.freed)} back.` : ""}`);
    if (result.problems.length) parts.push(`${files(result.problems.length, names)} could not be deleted:`);
    toast(parts.join(" "), { problems: result.problems });
  }, "Deleting…");
  moveOn(at);
}

function takeBack(id) {
  work(async () => {
    const result = await api.Undo(id);
    if (!result.problems.length) lastMove = 0;
    const parts = [];
    if (result.moved) parts.push(renamed.has(id) ? "Undone. The old name is back." : `Undone. ${files(result.moved)} back in ${result.moved === 1 ? "its old place" : "their old places"}.`);
    if (result.problems.length) parts.push(`${files(result.problems.length)} could not be brought back:`);
    toast(parts.join(" ") || "There was nothing to undo.", { problems: result.problems });
  }, "Undoing…");
}

function look(name) {
  const file = shown.find(f => f.id === name);
  if (!file) return;
  viewing = name;
  $("viewer-name").textContent = file.name;
  $("viewer-name").title = file.where ? `${file.where} › ${file.name}` : file.name;
  $("viewer-info").textContent = `${kinds[file.kind][0]}, ${size(file.size)}, ${day(file.modified)}`;
  const plain = () => page(file, true);
  $("viewer-file").replaceChildren(visual.has(file.format) ? el("img", { src: previewURL(file), alt: "", onerror: event => event.target.replaceWith(plain()) }) : file.format === "pdf" ? el("iframe", { src: previewURL(file), title: file.name }) : plain());
  const at = shown.indexOf(file);
  $("previous").disabled = at === 0;
  $("next").disabled = at === shown.length - 1;
  if (!$("viewer").open) $("viewer").showModal();
}

function step(by) {
  const next = shown[shown.findIndex(file => file.id === viewing) + by];
  if (next) look(next.id);
}

async function load() {
  const known = byName;
  const mine = ++loads;
  const before = edits;
  const [next, problem] = await api.Load().then(found => [found, ""], error => [{ ...view, files: [] }, String(error)]);
  const automatic = await api.Automatic().catch(() => auto);
  // The Microsoft Store allows donations only through a payment service, not with a UPI code.
  const support = upi && !next.store ? await api.Support().catch(() => thanks) : thanks;
  // Redrawing between pressing and letting go would lose the click.
  await released();
  if (mine !== loads) return;
  [view, failure, thanks] = [next, problem, support];
  if (before === edits) auto = automatic;
  view.files.forEach(file => { if (file.folder) file.size = known.get(file.id)?.size ?? -1; });
  document.body.classList.toggle("darwin", view.system === "darwin");
  document.body.classList.toggle("linux", view.system === "linux");
  $("reveal").textContent = `Show in ${view.fileManager || "folder"}`;
  $("promise").textContent = `Files you delete go to the ${view.trash}, so you can get them back.`;
  if (open !== "duplicates") twins = null;
  if (open !== "cleanup") clean = null;
  redraw();
  forgetOldThumbs();
  allPlaces();
  measure(view.files, () => view.files);
  if (open === "recent") await seek();
  if (open === "browse") await refreshHere();
  if (open === "duplicates") findTwins();
  if (open === "cleanup") findMess();
}

function redraw() {
  const top = $("content").scrollTop;
  group();
  draw();
  $("content").scrollTop = top;
}

async function measure(list, now) {
  let changed = false;
  for (const file of list.filter(file => file.folder)) {
    const bytes = await api.FolderSize(file.id);
    if (list !== now()) return;
    if (bytes === file.size) continue;
    file.size = bytes;
    changed = true;
  }
  if (changed) await released();
  // Redrawing in the middle of a drag would cancel it.
  if (changed && list === now() && !document.body.classList.contains("dragging")) redraw();
}

$("search").oninput = event => {
  query = event.target.value;
  selected.clear();
  if (open !== "recent") return draw();
  $("content").scrollTop = 0;
  seek();
};
$("search").onkeydown = async event => {
  if (event.key !== "ArrowDown" && event.key !== "Enter" || event.isComposing) return;
  event.preventDefault();
  if (open === "recent") await seek();
  tiles.values().next().value?.focus();
};
const selectAll = () => { selected = new Set(selectable()); mark(); };
$("all").onclick = () => {
  if (selectable().every(name => selected.has(name))) { selected.clear(); mark(); } else selectAll();
};
$("sort").onchange = event => { order = event.target.value; localStorage.setItem("order", order); group(); draw(); $("content").scrollTop = 0; };
$("update").onclick = () => api.OpenWebsite();
const arrange = to => { layout = to; localStorage.setItem("layout", to); draw(); };
$("as-icons").onclick = () => arrange("icons");
$("as-list").onclick = () => arrange("list");
$("home").onclick = () => open === "tools" ? stepBack() : goBack();
$("to-pdf").onclick = () => startWith(shown.filter(file => selected.has(file.id)));
$("support").onclick = () => visit("support");
$("previous").onclick = () => step(-1);
$("next").onclick = () => step(1);
$("delete").onclick = () => ask([...selected]);
$("viewer-delete").onclick = () => ask([viewing]);
$("close").onclick = () => $("viewer").close();
$("reveal").onclick = () => reveal(viewing);
$("viewer").onclick = event => { if (event.target === $("viewer")) $("viewer").close(); };
$("viewer").onclose = () => {
  const pick = tiles.get(viewing);
  viewing = null;
  $("viewer-file").replaceChildren();
  $("dock").append($("toast"));
  if (pick) pick.focus();
};
document.onkeydown = event => {
  if ($("confirm").open || $("rename").open || !$("menu").hidden) return;
  const typing = event.target.tagName === "INPUT";
  if (!typing && (event.key === "Delete" || event.key === "Backspace" && event.metaKey)) {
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
  if (event.altKey && event.key === "ArrowLeft" || event.metaKey && event.key === "[") { event.preventDefault(); if (!$("home").hidden) $("home").click(); }
  if (command && event.key === "f") { event.preventDefault(); $("search").focus(); }
  if (command && event.key === "a" && !typing) { event.preventDefault(); selectAll(); }
  if (command && event.key === "z" && !typing && lastMove) { event.preventDefault(); takeBack(lastMove); }
  if (event.key === "Escape") { selected.clear(); mark(); }
};
addEventListener("pointerdown", () => pressed = true, true);
["pointerup", "pointercancel", "dragstart", "dragend"].forEach(kind => addEventListener(kind, () => pressed = false, true));
const pause = ms => new Promise(done => setTimeout(done, ms));
async function released() {
  for (let i = 0; pressed && i < 20; i++) await pause(100);
}
// The click that brings the window forward is still going on here. Redrawing now would remove the button under it.
window.onfocus = async () => {
  await pause(200);
  await released();
  if (api && idle() && !choosing()) load();
};
// In full screen macOS hides its window buttons until the pointer touches the top, so the app shows its own.
// A window can keep its size when it goes full screen, so a resize alone doesn't tell.
let looked = 0;
async function showLights() {
  looked = Date.now();
  $("lights").hidden = view.system !== "darwin" || !await window.runtime?.WindowIsFullscreen?.();
}
// The change takes about a second.
const watchLights = () => [0, 400, 1000, 2000].forEach(ms => setTimeout(showLights, ms));
addEventListener("resize", watchLights);
addEventListener("pointermove", () => { if (Date.now() - looked > 500) showLights(); }, { passive: true });
$("quit").onclick = () => window.runtime.Quit();
$("shrink").onclick = () => { window.runtime.WindowUnfullscreen(); watchLights(); };
// macOS can't minimise a window in full screen. Hiding the app also leaves only its icon in the Dock, and a click there brings it back.
$("minimise").onclick = () => window.runtime.Hide();
const idle = () => !busy && !viewing && !$("confirm").open && !$("rename").open && $("menu").hidden && !document.body.classList.contains("dragging");
// Redrawing would close a menu the user has just opened.
let picking = 0;
const choosing = () => Date.now() - picking < 15000;
["pointerdown", "keydown"].forEach(kind => addEventListener(kind, event => { picking = event.target.tagName === "SELECT" ? Date.now() : 0; }, true));
addEventListener("change", () => picking = 0, true);
async function start() {
  api = window.go?.main?.App;
  if (!api) return setTimeout(start, 50);
  await load();
  if (window.runtime) $("search").focus();
  showLights();
  const version = await api.NewVersion();
  $("update").hidden = !version;
  $("update").firstChild.textContent = `Version ${version} is out`;
}
async function watch() {
  for (;;) {
    await pause(4000);
    if (api && auto && !document.hidden) await checkAutomatic().catch(() => {});
    if (api && !document.hidden && idle() && !choosing()) await (open === "recent" ? seek() : open === "browse" ? refreshHere() : null);
  }
}
prepareFind();
start();
watch();
