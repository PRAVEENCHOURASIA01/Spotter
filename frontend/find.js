// Recent files, search, folders, the right-click menu and renaming. app.js draws the rest of the window.
const placeIcons = { Videos: "Movies" };
// The folder on the screen: its path, its files (null until they are read) and the way to it from the sidebar.
let here = null;
// The last answer to a search. Without words it holds the newest files.
let found = null;
let past = [];
let asked = 0;
const renamed = new Set();
const midnight = days => { const day = new Date(); day.setHours(0, 0, 0, 0); day.setDate(day.getDate() - days); return day.getTime(); };
const searching = () => Boolean(query.trim() || $("type").value || $("time").value);
const list = names => names.length < 2 ? names.join("") : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;

function goBack() {
  const last = past.pop();
  if (!last) return visit(null, { back: true });
  visit(last.place, { path: last.path, words: last.words, back: true });
}

async function seek() {
  const mine = ++asked;
  const days = $("time").value;
  let next;
  try { next = await api.Find(query.trim(), $("type").value, days === "" ? 0 : midnight(Math.max(days - 1, 0))); } catch (error) { return toast(String(error)); }
  await released();
  if (mine !== asked || open !== "recent") return;
  next.files.forEach(file => { if (file.folder) file.size = unknown; });
  const changed = JSON.stringify(next) !== JSON.stringify(found);
  const waitForUser = !idle();
  if (changed && !waitForUser) { found = next; redraw(); }
  if (next.busy && !waitForUser) setTimeout(() => { if (mine === asked && open === "recent") seek(); }, next.ready ? 500 : 150);
}

function foundText() {
  if (!found?.files.length) return "";
  if (!searching()) return "From all your folders";
  return found.total > found.files.length ? `The first ${found.files.length} of ${found.total.toLocaleString()}` : files(found.total, found.files.map(file => file.id));
}

function recentPage() {
  if (!found || !found.ready && !found.files.length) return [el("div", { className: "late" }, empty("Looking through your files…", "This takes a moment the first time."))];
  const parts = [];
  if (found.ask.length && !query.trim()) parts.push(el("div", { className: "summary ask" }, icon("search"),
    el("p", {}, el("b", { textContent: `Search ${list(found.ask)} too?` }), el("span", { textContent: "Your Mac will ask if Spotter may look there. Click Allow. Nothing leaves your computer." })),
    el("button", { className: "quiet strong", textContent: "Search them too", onclick: searchAll })));
  if (found.blocked.length) parts.push(el("p", { className: "summary bad", textContent: `Your ${view.system === "darwin" ? "Mac" : "computer"} is blocking access to ${list(found.blocked)}, so files there are not found.${view.system === "darwin" ? " Open System Settings → Privacy & Security → Files and Folders, allow Spotter, then open the app again." : ""}` }));
  if (!found.files.length) {
    const words = query.trim();
    const filtered = $("type").value || $("time").value;
    const missing = found.ask.length ? ` ${list(found.ask)} ${found.ask.length === 1 ? "is" : "are"} not searched yet.` : "";
    const buttons = [];
    if (filtered) buttons.push(el("button", { className: "quiet strong", textContent: "Any type, any time", onclick: () => { $("type").value = $("time").value = ""; seek(); } }));
    if (missing) buttons.push(el("button", { className: "quiet strong", textContent: "Search them too", onclick: searchAll }));
    parts.push(empty(words || filtered ? "No matching files" : "No files yet", words ? `No file ${filtered ? "of this type and time " : ""}has ${quoted(words)} in its name.${missing}` : filtered ? `There is nothing like this in your folders.${missing}` : "Files you download or save will show up here.", ...buttons));
    return parts;
  }
  const grid = part => el("div", { className: `files ${layout}` }, ...part.map(file => tile(file, "", file.where)));
  if (query.trim()) return [...parts, grid(found.files)];
  const groups = [["Today", midnight(0)], ["Yesterday", midnight(1)], ["Last 7 days", midnight(6)], ["Last 30 days", midnight(29)], ["Older", -Infinity]];
  let before = Infinity;
  groups.forEach(([name, from]) => {
    const part = found.files.filter(file => file.time >= from && file.time < before);
    before = from;
    if (part.length) parts.push(el("h2", { textContent: name }), grid(part));
  });
  if (found.trimmed) parts.push(el("p", { className: "why end", textContent: "Only the 8 newest files of each subfolder are shown here. Search finds all of them." }));
  if (found.full) parts.push(el("p", { className: "why end", textContent: `You have a lot of files. Spotter searches the first ${found.count.toLocaleString()}.` }));
  return parts;
}

async function searchAll() {
  try { await api.SearchAll(); } catch (error) { toast(String(error)); }
  await load();
}

async function refreshHere() {
  const mine = here;
  const old = new Map((mine.files || []).map(file => [file.id, file]));
  let next, problem = "";
  try { next = await api.Browse(mine.path); } catch (error) { problem = String(error); }
  await released();
  if (here !== mine || mine.files && !idle()) return;
  const files = next?.files || [];
  files.forEach(file => { if (file.folder) file.size = old.get(file.id)?.size ?? -1; });
  const first = !mine.files;
  if (!first && problem === mine.problem && JSON.stringify(files) === JSON.stringify(mine.files)) return;
  Object.assign(mine, { files, problem, path: next?.path || mine.path, trail: next?.trail || mine.trail });
  redraw();
  measure(files, () => here?.files);
  if (first) allPlaces();
}

function hereEmpty() {
  if (!here.files) return el("div", { className: "late" }, empty(`Opening ${baseName(here.path)}…`, view.system === "darwin" ? "If your Mac asks, click Allow." : ""));
  return here.problem ? empty(`Can't open ${baseName(here.path)}`, here.problem) : empty("This folder is empty", "Files you put here will show up.");
}

function drawTrail() {
  const steps = here.trail.slice(0, -1).flatMap(place => [el("button", { textContent: place.name, onclick: () => enterFolder(place.path) }), " › "]);
  const count = shown.length ? `${files(shown.length, shown.map(file => file.id))}, ${size(total(shown))}` : "";
  $("subtitle").replaceChildren(...steps, count);
}

function enterFolder(path) {
  visit(path === view.folders[0]?.path ? null : "browse", { path });
}

async function openFile(file) {
  if (file.kind === "folder" && !file.whole) {
    if ($("viewer").open) $("viewer").close();
    return enterFolder(isPath(file.id) ? file.id : `${view.folders[0].path}${view.system === "windows" ? "\\" : "/"}${file.id}`);
  }
  try { await api.Open(file.id); } catch (error) { toast(String(error)); }
}

function walk(from, key) {
  const all = [...tiles.values()];
  const at = all.indexOf(from);
  let next = all[at + (key === "ArrowRight" ? 1 : -1)];
  if (key === "ArrowUp" || key === "ArrowDown") {
    const start = from.getBoundingClientRect();
    const down = key === "ArrowDown";
    // The closest file in the next row, whatever the width of the window is.
    const rows = (down ? all.slice(at + 1) : all.slice(0, at).reverse()).map(pick => [pick, pick.getBoundingClientRect()]).filter(([, box]) => down ? box.top >= start.bottom - 2 : box.bottom <= start.top + 2);
    const row = rows.filter(([, box]) => Math.abs(box.top - rows[0][1].top) < 2);
    next = row.sort((a, b) => Math.abs(a[1].left - start.left) - Math.abs(b[1].left - start.left))[0]?.[0];
    if (!next && !down) return $("search").focus();
  }
  next?.focus();
  next?.scrollIntoView({ block: "nearest" });
}

function dropHere(node, path) {
  node.ondragover = event => { if (!document.body.classList.contains("dragging")) return; event.preventDefault(); event.dataTransfer.dropEffect = "move"; node.classList.add("over"); };
  node.ondragleave = () => node.classList.remove("over");
  node.ondrop = event => { event.preventDefault(); node.classList.remove("over"); document.body.classList.remove("dragging"); send([...selected], path); };
}

async function addFolder() {
  try {
    const path = await api.AddFolder();
    if (!path) return;
    await load();
    enterFolder(path);
  } catch (error) { toast(String(error)); }
}

async function removeFolder(place) {
  try { await api.RemoveFolder(place.path); } catch (error) { return toast(String(error)); }
  const inside = open === "browse" && (here.trail[0]?.path || here.path) === place.path;
  past = past.filter(step => step.place !== "browse");
  if (inside) visit("recent", { back: true });
  await load();
  toast(`${place.name} is off the sidebar. The folder and its files are still where they were.`);
}

function showMenu(file, x, y) {
  const many = selected.has(file.id) && selected.size > 1 ? [...selected] : [file.id];
  const item = (name, action, className = "") => el("button", { role: "menuitem", className, textContent: name, onclick: () => { hideMenu(); action(); } });
  const parts = [
    item("Open", () => openFile(file)),
    item("Preview", () => look(file.id)),
    item(`Show in ${view.fileManager}`, () => reveal(file.id)),
  ];
  if (open === "recent") parts.push(item("Go to its folder", () => enterFolder(file.id.replace(/[\\/][^\\/]*$/, ""))));
  parts.push(item("Rename…", () => rename(file)), item(many.length > 1 ? `Move ${files(many.length, many)} to the ${view.trash}` : `Move to the ${view.trash}`, () => ask(many), "danger"));
  $("menu").replaceChildren(...parts);
  $("menu").back = tiles.get(file.id);
  $("menu").hidden = false;
  const box = $("menu").getBoundingClientRect();
  $("menu").style.left = `${Math.max(8, Math.min(x, innerWidth - box.width - 8))}px`;
  $("menu").style.top = `${Math.max(8, Math.min(y, innerHeight - box.height - 8))}px`;
  $("menu").firstChild.focus();
}

function hideMenu() {
  if ($("menu").hidden) return;
  $("menu").hidden = true;
  if ($("menu").back?.isConnected) $("menu").back.focus();
}
const reveal = id => api.Reveal(id).catch(error => toast(String(error)));

let renaming = null;
function rename(file) {
  if (busy) return;
  // The ending says which app opens the file, so it can't be changed by accident.
  const at = file.kind === "folder" && !file.whole ? -1 : file.name.lastIndexOf(".");
  renaming = { file, ending: at > 0 ? file.name.slice(at) : "" };
  $("new-name").value = at > 0 ? file.name.slice(0, at) : file.name;
  $("ending").textContent = renaming.ending;
  $("rename-problem").textContent = "";
  $("rename").showModal();
  $("new-name").select();
}

function placeOf(ids) {
  if (open === "browse") return baseName(here.path);
  if (open !== "recent") return "Downloads";
  return ids.length === 1 ? byName.get(ids[0])?.where.split(" › ").pop() || "its folder" : "their folders";
}

// app.js calls this once, when everything it needs is there.
function prepareFind() {
  $("menu").onkeydown = event => {
    const all = [...$("menu").children];
    const at = all.indexOf(document.activeElement);
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (step) { event.preventDefault(); all.at((at + step) % all.length).focus(); }
    if (event.key === "Escape" || event.key === "Tab") { event.preventDefault(); event.stopPropagation(); hideMenu(); }
  };
  addEventListener("pointerdown", event => { if (!$("menu").contains(event.target)) hideMenu(); }, true);
  addEventListener("blur", hideMenu);
  addEventListener("resize", hideMenu);
  $("content").addEventListener("scroll", hideMenu);
  $("rename-no").onclick = () => $("rename").close();
  $("rename").querySelector("form").onsubmit = async event => {
    event.preventDefault();
    if (busy || !renaming) return;
    const { file, ending } = renaming;
    const name = $("new-name").value.trim();
    let result;
    busy = "Renaming…";
    try { result = await api.Rename(file.id, name && name + ending); } catch (error) { $("rename-problem").textContent = String(error); }
    busy = "";
    if (!result) return $("new-name").focus();
    $("rename").close();
    if (!result.moved) return;
    renamed.add(result.id);
    lastMove = result.id;
    if (selected.delete(file.id)) selected.add(result.renamed);
    const shownNow = viewing === file.id;
    // The file has a new ID, and until the list is read again nothing has it.
    file.id = result.renamed;
    file.name = name + ending;
    if (shownNow) viewing = file.id;
    group();
    toast(`The new name is ${quoted(file.name)}.`, { undo: result.id });
    await load();
    if (shownNow && shown.some(other => other.id === file.id)) look(file.id);
  };

  $("type").replaceChildren(el("option", { value: "", textContent: "Any type" }), ...Object.entries(kinds).filter(([kind]) => kind !== "other").map(([kind, names]) => el("option", { value: kind, textContent: names[1] })));
  $("type").onchange = $("time").onchange = () => { selected.clear(); $("content").scrollTop = 0; seek(); };
  $("open").onclick = () => openFile(byName.get(viewing));
  $("viewer-rename").onclick = () => rename(byName.get(viewing));
}
