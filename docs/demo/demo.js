// The website shows the real app screens. This file stands in for the part that touches real files.
const fresh = () => [
  ["Mountain wallpaper.jpg", "jpeg", "image", 3.4e6, 0.1], ["Ocean evening.jpg", "jpeg", "image", 4.1e6, 0.2], ["Electricity bill June.pdf", "pdf", "pdf", 184e3, 0.4],
  ["Goa trip", "", "folder", 612e6, 1], ["Holiday clip.mp4", "mp4", "video", 1.84e9, 1.2], ["Ocean evening (1).jpg", "jpeg", "image", 4.1e6, 1.5],
  ["Resume.docx", "docx", "document", 48e3, 2], ["Train ticket.pdf", "pdf", "pdf", 96e3, 3], ["Desert wallpaper.jpg", "jpeg", "image", 2.9e6, 3.5],
  ["ID card photo.jpeg", "jpeg", "image", 845e3, 4], ["Photos backup.zip", "zip", "archive", 942e6, 130], ["Monthly budget.xlsx", "xlsx", "sheet", 64e3, 6],
  ["Train ticket (1).pdf", "pdf", "pdf", 96e3, 2.5], ["Ocean evening (2).jpg", "jpeg", "image", 4.1e6, 0.9], ["Voice note.m4a", "m4a", "audio", 1.3e6, 8],
  ["Forest morning.jpg", "jpeg", "image", 3.7e6, 9], ["Video editor.dmg", "dmg", "installer", 2.6e9, 40], ["Rent agreement.pdf", "pdf", "pdf", 210e3, 14], ["Invoice 0042.pdf", "pdf", "pdf", 71e3, 20],
  ["Beach.jpg", "jpeg", "image", 3.1e6, 1, "/Downloads/Goa trip", "Ocean evening.jpg"], ["Hotel booking.pdf", "pdf", "pdf", 132e3, 5, "/Downloads/Goa trip"],
  ["Travel", "", "folder", 5.4e6, 11, "/Documents"], ["Work", "", "folder", 2.2e6, 0.3, "/Documents"], ["Passport scan.pdf", "pdf", "pdf", 820e3, 60, "/Documents/Travel"], ["Flight ticket Goa.pdf", "pdf", "pdf", 118e3, 11, "/Documents/Travel"], ["Packing list.txt", "txt", "document", 2e3, 10, "/Documents/Travel"],
  ["Project plan.docx", "docx", "document", 86e3, 0.3, "/Documents/Work"], ["Sales 2026.xlsx", "xlsx", "sheet", 240e3, 1.6, "/Documents/Work"], ["Pitch.pptx", "pptx", "slides", 1.9e6, 5, "/Documents/Work"], ["Rent receipt.pdf", "pdf", "pdf", 64e3, 25, "/Documents"],
  ["To do.txt", "txt", "document", 1e3, 0.15, "/Desktop"], ["Wallpaper.jpg", "jpeg", "image", 3.4e6, 18, "/Desktop", "Mountain wallpaper.jpg"],
  ["Family", "", "folder", 7.8e6, 6, "/Pictures"], ["Sunset walk.jpg", "jpeg", "image", 2.9e6, 6, "/Pictures/Family", "Desert wallpaper.jpg"], ["Trees.jpg", "jpeg", "image", 3.7e6, 33, "/Pictures/Family", "Forest morning.jpg"],
].map(([name, format, kind, size, days, at = "/Downloads", art = name]) => named({ name, format, kind, size, at, art, folder: kind === "folder", modified: Math.round(opened - days * 864e5) }));
// Like the real app, a file in Downloads is known by its name and any other file by its path.
const named = file => ({ ...file, id: file.at === "/Downloads" ? file.name : `${file.at}/${file.name}`, time: file.modified });
const opened = Date.now();
const inside = at => pretend.filter(file => file.at === at);
const rest = ms => new Promise(done => setTimeout(done, ms));
const windows = /Windows/.test(navigator.userAgent), linux = /Linux|X11/.test(navigator.userAgent) && !/Android/.test(navigator.userAgent);
let pretend = [];
let own = [];
let sent = [];
const plain = () => ({ rules: {}, wait: 300, background: true, running: true, trouble: {}, blocked: "", problem: "", waiting: [], moved: [] });
let routine = plain();
const downloads = { image: "Sunrise.jpg", pdf: "Boarding pass.pdf", document: "Meeting notes.docx", sheet: "Expenses.xlsx", slides: "Lesson 4.pptx", video: "Birthday.mp4", audio: "Interview.mp3", archive: "Album.zip", installer: "Music player.dmg" };
// A new download arrives, and a few seconds later it moves by itself.
async function arrive(kind) {
  const mine = routine;
  const name = downloads[kind];
  if (inside("/Downloads").some(file => file.name === name) || mine.moved.some(item => item.name === name)) return;
  await rest(900);
  if (mine !== routine || !mine.rules[kind]) return;
  pretend.push(named({ name, format: name.split(".").pop().replace("jpg", "jpeg"), kind, size: 640e3, at: "/Downloads", folder: false, modified: Date.now() }));
  mine.waiting.push({ name, kind, folder: mine.rules[kind], seconds: 4, why: "" });
  await load();
  await rest(3200);
  const at = mine.waiting.findIndex(item => item.name === name);
  if (mine !== routine || at < 0) return;
  const [item] = mine.waiting.splice(at, 1);
  put(take([name]), item.folder);
  mine.moved.unshift({ id: Date.now(), name, kind, path: `${item.folder}/${name}`, time: Date.now(), already: false, undone: false });
  await checkAutomatic();
}
// What is inside a folder goes with it.
const take = ids => { const gone = pretend.filter(file => ids.includes(file.id)); const deep = pretend.filter(file => gone.some(one => one.folder && (file.at + "/").startsWith(`${one.at}/${one.name}/`))); pretend = pretend.filter(file => !gone.includes(file) && !deep.includes(file)); return Object.assign(gone, { deep }); };
function put(gone, to) {
  gone.forEach(file => {
    let name = file.name;
    for (let n = 2; inside(to).some(other => other.name === name); n++) name = file.name.replace(/(\.\w+)?$/, ` (${n})$1`);
    pretend.push(named({ ...file, name, at: to }));
    gone.deep.filter(one => (one.at + "/").startsWith(`${file.at}/${file.name}/`)).forEach(one => pretend.push(named({ ...one, at: one.at.replace(`${file.at}/${file.name}`, `${to}/${name}`) })));
  });
}
pretend = fresh();
const main = ["Downloads", "Pictures", "Documents", "Desktop", windows || linux ? "Videos" : "Movies", "Music"].map(name => ({ name, path: `/${name}`, added: false, ask: false }));
const whereIs = file => file.at.slice(1).replaceAll("/", " › ");
const result = values => ({ id: 0, moved: 0, already: 0, deleted: 0, problems: [], ...values });

window.go = { main: { App: {
  Load: async () => {
    previewURL = file => `preview/${encodeURIComponent(pretend.find(one => one.id === file.id)?.art || file.name)}?v=${file.modified}`;
    return {
      system: windows ? "windows" : linux ? "linux" : "darwin", fileManager: windows ? "File Explorer" : linux ? "folder" : "Finder", trash: windows ? "Recycle Bin" : "Trash",
      files: inside("/Downloads").map(file => ({ ...file })).sort((a, b) => b.modified - a.modified),
      photos: ["jpeg", "png"],
      places: main.slice(1),
      folders: [...main, ...own],
    };
  },
  Find: async (words, kind, since) => {
    const list = words.toLowerCase().split(/\s+/).filter(Boolean);
    const rank = file => { const name = file.name.toLowerCase(); return name.startsWith(words.toLowerCase()) ? 0 : list.every(word => name.includes(word)) ? 1 : 2; };
    const files = pretend.filter(file => (kind ? file.kind === kind : !file.folder || words) && file.time >= since && list.every(word => `${file.at} ${file.name}`.toLowerCase().includes(word)) && (!list.length || list.some(word => file.name.toLowerCase().includes(word))))
      .map(file => ({ ...file, where: whereIs(file) })).sort((a, b) => (words ? rank(a) - rank(b) : 0) || b.time - a.time);
    return { files, total: files.length, count: pretend.length, ready: true, busy: false, full: false, trimmed: false, ask: [], blocked: [] };
  },
  Browse: async id => {
    const path = isPath(id) ? id : `/Downloads/${id}`;
    const names = path.slice(1).split("/");
    return { path, files: inside(path).map(file => ({ ...file })), trail: names.map((name, i) => ({ name, path: `/${names.slice(0, i + 1).join("/")}` })) };
  },
  SearchAll: async () => {},
  AddFolder: async () => { throw "This is a demo, so it can't open your own folders."; },
  RemoveFolder: async () => {},
  Open: async () => { throw "This is a demo, so there is no real file to open."; },
  Rename: async (id, name) => {
    if (!name) throw "Type a name.";
    if (/[/\\:*?"<>|]/.test(name)) throw 'A name can\'t contain / \\ : * ? " < > or |';
    const [file] = pretend.filter(file => file.id === id);
    if (name === file.name) return result({ renamed: id });
    if (inside(file.at).some(other => other !== file && other.name.toLowerCase() === name.toLowerCase())) throw "Something with this name is already there. Choose another one.";
    const old = pretend;
    const before = `${file.at}/${file.name}`;
    pretend = pretend.map(one => one === file ? named({ ...one, name }) : (one.at + "/").startsWith(before + "/") ? named({ ...one, at: one.at.replace(before, `${file.at}/${name}`) }) : one);
    sent.push(() => { pretend = old; });
    return result({ id: sent.length, moved: 1, renamed: named({ ...file, name }).id });
  },
  Move: async (ids, to) => {
    routine.waiting = routine.waiting.filter(item => !ids.includes(item.name));
    const old = pretend;
    const stuck = pretend.filter(file => ids.includes(file.id) && file.at === to);
    const gone = take(ids.filter(id => !stuck.some(file => file.id === id)));
    put(gone, to);
    sent.push(() => { pretend = old; });
    sent.at(-1).count = gone.length;
    return result({ id: sent.length, moved: gone.length, problems: stuck.map(file => ({ name: file.name, reason: "It is already in this folder." })) });
  },
  Undo: async id => { const back = sent[id - 1]; if (!back) return result(); sent[id - 1] = null; back(); return result({ moved: back.count || 1 }); },
  Delete: async names => { const gone = take(names); return result({ deleted: gone.length, freed: gone.reduce((sum, file) => sum + file.size, 0) }); },
  Cleanup: async () => {
    const copies = await window.go.main.App.Duplicates();
    const extra = new Set(copies.flatMap(names => names.slice(1)));
    const old = (days, test) => inside("/Downloads").filter(file => !file.folder && !extra.has(file.name) && opened - file.modified > days * 864e5 && test(file)).map(file => file.name);
    return { copies, installers: old(14, file => file.kind === "installer"), big: old(90, file => file.kind !== "installer" && file.size >= 1e8) };
  },
  Automatic: async () => JSON.parse(JSON.stringify(routine)),
  SetRule: async (kind, folder) => {
    routine.waiting = routine.waiting.filter(item => item.kind !== kind);
    if (!folder) { delete routine.rules[kind]; return []; }
    const here = inside("/Downloads").filter(file => file.kind === kind).map(file => file.name);
    routine.rules[kind] = folder;
    arrive(kind);
    return here;
  },
  SetWait: async seconds => { routine.wait = seconds; },
  SetBackground: async on => { routine.background = on; },
  KeepHere: async names => { routine.waiting = routine.waiting.filter(item => !names.includes(item.name)); },
  UndoAutomatic: async ids => {
    const back = routine.moved.filter(item => ids.includes(item.id) && !item.undone);
    back.forEach(item => { item.undone = true; pretend = pretend.filter(file => file.id !== item.path); pretend.push(named({ at: "/Downloads", name: item.name, format: item.name.split(".").pop().replace("jpg", "jpeg"), kind: item.kind, size: 640e3, folder: false, modified: item.time })); });
    return result({ moved: back.length });
  },
  Support: async () => ({ sorted: 0, freed: 0, ask: false, done: false }),
  AnswerSupport: async () => {},
  Duplicates: async () => {
    const same = new Map();
    inside("/Downloads").forEach(file => { const name = file.name.replace(/ \(\d\)(?=\.)/, ""); same.set(name, [...(same.get(name) || []), file.name].sort((a, b) => a.length - b.length || a.localeCompare(b))); });
    return [...same.values()].filter(names => names.length > 1);
  },
  BringFiles: async () => { throw "This is a demo, so it can't open your own files."; },
  CountPages: async id => ({ "Rent agreement.pdf": 9, "Electricity bill June.pdf": 2 })[id] || 1,
  ClosePDF: async () => {},
  PDFProgress: async () => steps,
  StopPDF: async () => { steps.stop = true; },
  MakePDF: async (tool, names, pages) => {
    const [first] = names.map(name => name.replace(/^.*\//, "").replace(/\.[^.]+$/, ""));
    const used = pretend.filter(file => names.includes(file.id));
    const before = used.reduce((sum, file) => sum + file.size, 0);
    steps = { doing: tool === "photos" || tool === "pictures" ? "write" : "check", done: 0, total: tool === "photos" ? names.length : pages.length || 4 };
    for (; steps.done < steps.total; steps.done++) { await rest(1100 / steps.total); if (steps.stop) throw "Stopped."; }
    const together = names.length > 1 ? `${first} and ${names.length - 1} more` : first;
    const many = tool === "pictures" && pages.length > 1;
    const plan = { photos: [`${together}.pdf`, before], join: [`${together}.pdf`, before], pages: [`${first} ${pages.length === 1 ? `page ${pages[0]}` : `${pages.length} pages`}.pdf`, before * .6], smaller: [`${first} smaller.pdf`, before * .3], pictures: [many ? `${first} pictures` : `${first} page ${pages[0]}.jpg`, 9e5] };
    let [name, bytes] = plan[tool];
    for (let n = 2; inside("/Downloads").some(file => file.name === name); n++) name = plan[tool][0].replace(/(\.\w+)?$/, ` (${n})$1`);
    pretend.push(named({ name, at: "/Downloads", format: many ? "" : tool === "pictures" ? "jpeg" : "pdf", kind: many ? "folder" : tool === "pictures" ? "image" : "pdf", size: Math.round(bytes), folder: many, modified: Date.now() }));
    return { name, folder: many, size: Math.round(bytes), before, signed: false };
  },
  FolderSize: async id => pretend.find(file => file.id === id)?.size ?? 0,
  NewVersion: async () => "",
  OpenWebsite: async () => {},
  ChooseFolder: async () => "/Work",
  Reveal: async () => { throw "This is a demo, so there is no real file to show."; },
} } };

let steps = {};
let turn = 0;
let touched = false;
let visible = false;
let later;
let pointer;

async function press(run, node) {
  if (run !== turn || !node) throw "stopped";
  const box = $("content").getBoundingClientRect();
  const spot = node.getBoundingClientRect();
  if ($("content").contains(node) && (spot.top < box.top + 80 || spot.bottom > box.bottom - 120)) $("content").scrollTop += spot.top - box.top - box.height / 3;
  const at = node.getBoundingClientRect();
  pointer.style.transform = `translate(${at.left + at.width / 2}px, ${at.top + at.height / 2}px)`;
  await rest(850);
  if (run !== turn) throw "stopped";
  pointer.firstChild.animate([{ transform: "scale(1)" }, { transform: "scale(.78)" }, { transform: "scale(1)" }], 260);
  node.click();
  await rest(450);
}

const inNav = name => [...document.querySelectorAll("#nav button")].find(button => button.textContent.startsWith(name));

async function play() {
  if (touched || !visible) return;
  const run = ++turn;
  pointer.style.opacity = 1;
  try {
    while (run === turn) {
      pretend = fresh();
      sent = [];
      routine = plain();
      $("toast").hidden = true;
      past = [];
      visit("recent", { back: true });
      await load();
      await rest(1400);
      await press(run, $("search"));
      for (const letter of "ticket") { query = $("search").value += letter; await seek(); await rest(150); if (run !== turn) throw "stopped"; }
      await rest(1800);
      await press(run, inNav("Downloads"));
      await rest(900);
      await press(run, tiles.get("Mountain wallpaper.jpg"));
      await press(run, tiles.get("Ocean evening.jpg"));
      await press(run, $("places").firstChild);
      await rest(1700);
      await press(run, inNav("Automatic tidying"));
      await rest(900);
      const choice = () => document.querySelector("[data-key=rule-pdf]");
      await press(run, choice());
      choice().value = "/Documents";
      choice().dispatchEvent(new Event("change", { bubbles: true }));
      await rest(1500);
      for (let i = 0; i < 60 && run === turn && !routine.moved.length; i++) await rest(100);
      await rest(2600);
      const card = (kind, name) => [...document.querySelectorAll(kind)].find(node => node.textContent.startsWith(name));
      await press(run, inNav("PDF tools"));
      await rest(900);
      await press(run, card(".tool", "Join PDFs"));
      await press(run, document.querySelectorAll("#content .pick")[0]);
      await press(run, document.querySelectorAll("#content .pick")[1]);
      await press(run, $("go"));
      await rest(3200);
      await press(run, inNav("Clean up"));
      await rest(1500);
      await press(run, $("free-now"));
      await rest(2200);
      await press(run, inNav("Downloads"));
      await rest(1600);
    }
  } catch (error) {
    if (error !== "stopped") throw error;
  }
}

function stop() {
  turn++;
  clearTimeout(later);
  pointer.style.opacity = 0;
}

addEventListener("load", () => {
  pageURL = (file, n) => {
    const lines = Array.from({ length: 11 }, (_, i) => `<path d="M18 ${44 + i * 11}h${i % 4 === 3 ? 48 : 104 - (i * n) % 17}"/>`).join("");
    return `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="140" height="198"><path fill="#fff" d="M0 0h140v198H0z"/><path fill="none" stroke="#17201d" stroke-width="6" d="M18 26h${40 + (n * 13) % 40}"/><g fill="none" stroke="#b8c2be" stroke-width="3">${lines}</g></svg>`)}`;
  };
  pointer = el("div", { style: "position:fixed;left:0;top:0;z-index:9;pointer-events:none;opacity:0;transform:translate(60vw,60vh);transition:transform .8s cubic-bezier(.4,0,.2,1),opacity .4s" });
  pointer.innerHTML = '<svg viewBox="0 0 24 24" style="width:30px;height:30px;transform-origin:4px 3px;fill:#111;stroke:#fff;stroke-width:1.500;filter:drop-shadow(0 2px 4px #0006)"><path d="M4 3v16l4.500-4 2.800 6 2.700-1.200-2.800-6H17z"/></svg>';
  document.body.append(pointer);
  ["pointerdown", "keydown"].forEach(kind => addEventListener(kind, () => { touched = true; stop(); }));
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  // A mouse that is only passing by pauses the show. A click or a key hands the app over to the visitor.
  ["pointermove", "wheel"].forEach(kind => addEventListener(kind, () => { if (touched) return; stop(); later = setTimeout(play, 4000); }, { passive: true }));
  new IntersectionObserver(([entry]) => { visible = entry.isIntersecting; stop(); play(); }, { threshold: .35 }).observe(document.body);
});
