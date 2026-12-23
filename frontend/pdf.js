// The PDF tools. app.js draws the rest of the window and calls pdfPage when this page is open.
const tools = {
  photos: { name: "Photos to one PDF", text: "Put photos together in one file, one on each page.", mark: "Pictures", color: "image", many: 1, action: "Make the PDF", doing: "Making your PDF…" },
  join: { name: "Join PDFs", text: "Make one PDF out of several.", mark: "join", color: "pdf", many: 2, action: "Join them", doing: "Joining your PDFs…" },
  pages: { name: "Take pages out", text: "Save some pages as a new PDF, or save a copy without them.", mark: "out", color: "document", doing: "Making your PDF…" },
  pictures: { name: "Pages to pictures", text: "Save pages as JPG pictures.", mark: "frames", color: "audio", doing: "Making your pictures…" },
  smaller: { name: "Make a PDF smaller", text: "So that it fits in an email or an upload form.", mark: "smaller", color: "sheet", doing: "Making your PDF smaller…" },
};
// What the user is doing: the tool, the files in the order they were clicked, and where they are in it.
let job = null;
let brought = [];

const isPhoto = file => (view.photos || []).includes(file.format);
const fits = (tool, file) => tools[tool].mark === "Pictures" ? isPhoto(file) : file.kind === "pdf";
const idOf = file => file.id;
const options = () => [...brought, ...view.files.filter(file => !file.folder)].filter(file => fits(job.tool, file));
const pagesWord = n => `${n.toLocaleString()} page${n === 1 ? "" : "s"}`;
const things = n => job.tool === "photos" ? `${n.toLocaleString()} photo${n === 1 ? "" : "s"}` : `${n.toLocaleString()} PDF${n === 1 ? "" : "s"}`;

function pdfTitle() {
  return job?.tool ? tools[job.tool].name : pages.tools;
}

function pdfPage() {
  if (!job?.tool) return menu();
  if (job.stage === "choose") return chooser();
  return job.nodes ??= { pages: pagePicker, working: waiting, done: finished }[job.stage]();
}

function enter(stage, values = {}) {
  job = { ...job, ...values, stage, nodes: null };
  draw();
  $("content").scrollTop = 0;
}

function menu() {
  const file = job?.file;
  const list = Object.entries(tools).filter(([, tool]) => !file || !tool.many);
  return [
    el("p", { className: "why lead", textContent: file ? `What do you want to do with ${quoted(file.name)}?` : `Your files are not uploaded. Everything happens on this ${view.system === "darwin" ? "Mac" : "computer"}, and the originals stay as they are.` }),
    el("div", { className: "tools" }, ...list.map(([id, tool]) => el("button", { className: "tool", style: `--kind: var(--${tool.color})`, onclick: () => pickTool(id, file) },
      el("i", {}, icon(tool.mark)), el("b", { textContent: tool.name }), el("small", { textContent: tool.text })))),
  ];
}

function pickTool(id, file) {
  job = { tool: id, files: [], stage: "choose" };
  query = $("search").value = "";
  if (file) use(file); else enter("choose");
}

// The PDF tools button next to a selection skips the choosing.
function startWith(chosen) {
  // Files from other folders are not in the list of Downloads, so they are brought along.
  brought.push(...chosen.filter(file => isPath(file.id) && !brought.some(other => other.id === file.id)));
  visit("tools");
  if (chosen.every(isPhoto)) job = { tool: "photos", files: chosen.map(idOf), stage: "choose" };
  else if (chosen.length > 1) job = { tool: "join", files: chosen.map(idOf), stage: "choose" };
  else job = { tool: null, file: chosen[0] };
  draw();
}

let pageURL = (file, n) => isPath(file.id) ? `page/file?path=${encodeURIComponent(file.id)}&n=${n}&v=${file.modified}` : `page/${encodeURIComponent(file.id)}?n=${n}&v=${file.modified}`;
const canStart = chosen => chosen.length > 0 && (chosen.every(file => file?.kind === "pdf") || chosen.every(file => file && !file.folder && isPhoto(file)));

function chooser() {
  const tool = tools[job.tool];
  const known = options();
  job.files = job.files.filter(id => known.some(file => idOf(file) === id));
  const words = query.trim().toLowerCase();
  const list = known.filter(file => file.name.toLowerCase().includes(words)).sort(orders[order]);
  const kind = job.tool === "photos" ? "photos" : "PDFs";
  const elsewhere = el("button", { className: "quiet", textContent: "From another folder…", onclick: bring });
  if (!known.length) return [el("div", { className: "empty" }, el("b", { textContent: `No ${kind} in Downloads` }), el("span", { textContent: `You can use ${kind} from any other folder.` }), el("div", { className: "row" }, elsewhere))];
  const bar = el("div", { className: "summary start" }, el("p", {}, el("b", { id: "count" }), el("span", { id: "how" })), elsewhere);
  if (tool.many) bar.append(el("button", { id: "go", className: "quiet strong", textContent: tool.action, onclick: () => run(job.files) }));
  const all = el("button", { className: "link", id: "every", onclick: () => {
    const ids = list.map(idOf);
    job.files = ids.every(id => job.files.includes(id)) ? job.files.filter(id => !ids.includes(id)) : [...job.files, ...ids.filter(id => !job.files.includes(id))];
    markFiles(list);
  } });
  const grid = el("div", { className: "files icons" }, ...list.map(file => {
    const pick = el("button", { className: "pick", title: file.name, onclick: () => {
      if (!tool.many) return use(file);
      const id = idOf(file);
      job.files = job.files.includes(id) ? job.files.filter(other => other !== id) : [...job.files, id];
      markFiles(list);
    } }, el("div", { className: "thumb" }, drawable(file) ? picture(file, () => page(file)) : page(file)),
    el("span", { className: "name" }, el("span", { textContent: file.name })), el("span", { className: "size", textContent: size(file.size) }));
    pick.dataset.id = idOf(file);
    return el("div", { className: "file" }, pick, tool.many ? el("span", { className: "tick number" }) : "");
  }));
  const parts = [bar];
  if (tool.many && list.length) parts.push(el("div", { className: "above" }, all));
  parts.push(list.length ? grid : el("p", { className: "why lead", textContent: `Nothing here has ${quoted(query.trim())} in its name.` }));
  queueMicrotask(() => markFiles(list));
  return parts;
}

function markFiles(list) {
  if (!$("count")) return;
  const tool = tools[job.tool];
  const n = job.files.length;
  $("count").textContent = tool.many ? n ? `${things(n)} chosen` : `Choose your ${job.tool === "photos" ? "photos" : "PDFs"}` : "Choose a PDF";
  $("how").textContent = tool.many ? "Click them in the order you want. The numbers show the order in the new PDF." : "Click the one you want to use. It stays as it is.";
  if ($("go")) $("go").disabled = n < tool.many;
  if ($("every")) $("every").textContent = list.every(file => job.files.includes(idOf(file))) ? "Clear all" : "Choose all";
  document.querySelectorAll("#content .pick").forEach(pick => {
    const at = job.files.indexOf(pick.dataset.id);
    if (tool.many) pick.setAttribute("aria-pressed", at >= 0);
    if (pick.nextSibling?.classList) pick.nextSibling.textContent = at >= 0 ? at + 1 : "";
  });
}

async function bring() {
  const mine = job;
  try {
    const found = await api.BringFiles(job.tool === "photos");
    if (job !== mine || !found?.length) return;
    const usable = found.filter(file => fits(job.tool, file));
    brought.push(...usable);
    if (usable.length < found.length) toast("Some of these files can't be used here.");
    if (!usable.length) return;
    if (!tools[job.tool].many) return use(usable[0]);
    job.files.push(...usable.map(idOf));
    draw();
  } catch (error) { toast(String(error)); }
}

async function use(file) {
  if (job.tool === "smaller") return run([idOf(file)]);
  const mine = job;
  if (mine.opening) return;
  mine.opening = true;
  $("toast").hidden = true;
  try {
    const count = await api.CountPages(idOf(file));
    if (job !== mine) return;
    const every = Array.from({ length: count }, (_, i) => i + 1);
    enter("pages", { file, count, ticked: new Set(job.tool === "pictures" || count === 1 ? every : []), opening: false });
  } catch (error) {
    mine.opening = false;
    toast(String(error));
    if (job === mine) enter("choose");
  }
}

const ticked = () => [...job.ticked].sort((a, b) => a - b);

// 1, 2, 3 and 8 are written as "1-3, 8".
function writePages(list) {
  const parts = [];
  list.forEach(n => { const last = parts.at(-1); last && last[1] === n - 1 ? last[1] = n : parts.push([n, n]); });
  return parts.map(([from, to]) => from === to ? from : `${from}-${to}`).join(", ");
}

function readPages(text, count) {
  const found = new Set();
  for (const part of text.split(/[,;]+/).map(part => part.trim()).filter(Boolean)) {
    const match = part.match(/^(\d+)(?:\s*[-–]\s*(\d+))?$/);
    if (!match) return null;
    const from = Number(match[1]), to = Number(match[2] || match[1]);
    if (from < 1 || to > count || from > to) return null;
    for (let n = from; n <= to; n++) found.add(n);
  }
  return found;
}

function pagePicker() {
  const { file, count } = job;
  const pictures = job.tool === "pictures";
  const field = el("input", { id: "which", type: "text", placeholder: "1-3, 8", autocomplete: "off", spellcheck: false, "aria-label": "Pages", oninput: () => {
    const found = readPages(field.value, count);
    field.setAttribute("aria-invalid", !found);
    if (found) { job.ticked = found; markPages(false); }
  }, onblur: () => markPages(true) });
  const save = el("button", { id: "go", className: "quiet strong", onclick: () => run([idOf(file)], ticked()) });
  const rest = el("button", { id: "rest", className: "quiet", textContent: "Save without them", onclick: () => run([idOf(file)], Array.from({ length: count }, (_, i) => i + 1).filter(n => !job.ticked.has(n))) });
  const all = el("button", { className: "link", id: "every", onclick: () => { job.ticked = new Set(job.ticked.size === count ? [] : Array.from({ length: count }, (_, i) => i + 1)); markPages(true); } });
  let from = null;
  const sheets = Array.from({ length: count }, (_, i) => {
    const n = i + 1;
    const picture = el("img", { alt: "", loading: "lazy", draggable: false, src: pageURL(file, n), onerror: () => picture.remove() });
    const pick = el("button", { className: "pick", "aria-label": `Page ${n}`, onclick: event => {
      if (event.shiftKey && from !== null) for (let k = Math.min(from, n); k <= Math.max(from, n); k++) job.ticked.add(k);
      else { job.ticked.has(n) ? job.ticked.delete(n) : job.ticked.add(n); from = n; }
      markPages(true);
    } }, el("div", { className: "thumb" }, picture), el("span", { className: "name" }, el("span", { textContent: n })));
    pick.dataset.page = n;
    return el("div", { className: "file" }, pick, el("span", { className: "tick" }, icon("check")));
  });
  queueMicrotask(() => markPages(true));
  return [
    el("div", { className: "summary start" }, el("p", {}, el("b", { id: "count" }), el("span", { textContent: `${file.name}, ${pagesWord(count)}` })), pictures ? "" : rest, save),
    el("div", { className: "above" }, el("label", {}, "Pages", field), all, el("span", { textContent: "Click pages, or type their numbers." })),
    el("div", { className: "files icons sheets" }, ...sheets),
  ];
}

function markPages(write) {
  if (job?.stage !== "pages" || !$("which")) return;
  const n = job.ticked.size;
  const pictures = job.tool === "pictures";
  if (write) { $("which").value = writePages(ticked()); $("which").setAttribute("aria-invalid", false); }
  $("count").textContent = n ? `${pagesWord(n)} ticked` : "Tick the pages you want";
  $("go").textContent = pictures ? `Save ${n === 1 ? "1 picture" : `${n.toLocaleString()} pictures`}` : `Save ${n === 1 ? "this page" : `these ${n || ""} pages`.replace("  ", " ")}`;
  $("go").disabled = !n;
  if ($("rest")) { $("rest").disabled = !n || n === job.count; $("rest").textContent = n === 1 ? "Save without it" : "Save without them"; }
  $("every").textContent = n === job.count ? "Untick all" : "Tick all";
  document.querySelectorAll(".sheets .pick").forEach(pick => pick.setAttribute("aria-pressed", job.ticked.has(Number(pick.dataset.page))));
}

function waiting() {
  return [el("div", { className: "empty" }, el("b", { textContent: tools[job.tool].doing }), el("span", { id: "doing", textContent: "Getting ready…" }),
    el("div", { id: "bar", className: "bar", role: "progressbar", "aria-label": "Progress" }, el("i")),
    el("div", { className: "row" }, el("button", { className: "quiet", textContent: "Stop", onclick: event => { event.target.disabled = true; api.StopPDF(); } })))];
}

async function follow(mine) {
  const parts = { read: [0, .15], write: [.15, .4], check: [.4, 1] };
  while (job === mine && mine.stage === "working") {
    const { doing, done, total } = await api.PDFProgress().catch(() => ({}));
    const unit = mine.tool === "photos" ? "Photo" : "Page";
    if ($("doing") && doing) {
      const [from, to] = ["photos", "pictures"].includes(mine.tool) ? [0, 1] : parts[doing];
      $("bar").firstChild.style.width = `${100 * (from + (to - from) * done / Math.max(1, total))}%`;
      $("doing").textContent = doing === "check" ? `Comparing page ${(done + 1).toLocaleString()} of ${total.toLocaleString()} with the original`
        : doing === "read" ? "Reading…" : ["photos", "pictures"].includes(mine.tool) && total > 1 ? `${unit} ${(done + 1).toLocaleString()} of ${total.toLocaleString()}` : "Writing the new file…";
    }
    await pause(200);
  }
}

async function run(ids, chosen = []) {
  if (job.stage === "working") return;
  $("toast").hidden = true;
  const before = { ...job, nodes: null };
  enter("working");
  const mine = job;
  follow(mine);
  let made, problem;
  try { made = await api.MakePDF(mine.tool, ids, chosen); } catch (error) { problem = String(error); }
  api.ClosePDF();
  mine.stage = "";
  if (problem) {
    // The pages need the PDF to be open again.
    if (job === mine) job = before.stage === "pages" ? { tool: before.tool, files: [], stage: "choose" } : before;
    if (open === "tools") draw();
    if (problem !== "Stopped.") toast(problem);
    if (before.stage === "pages" && open === "tools") { await use(before.file); if (job.stage === "pages") { job.ticked = before.ticked; markPages(true); } }
    return;
  }
  if (job === mine) job = { ...mine, stage: "done", nodes: null, made, sources: ids.length, count: chosen.length };
  if (open !== "tools") toast(`${quoted(made.name)} is in Downloads.`);
  await load();
}

function finished() {
  const { made, tool, sources, count } = job;
  const about = tool === "smaller" ? `${size(made.size)} instead of ${size(made.before)}` : made.folder ? `${count.toLocaleString()} pictures in a new folder` : size(made.size);
  return [el("div", { className: "empty done" }, el("i", {}, icon("check")),
    el("b", { textContent: made.name }),
    el("span", { textContent: `${about}. It is in Downloads, and ${sources === 1 ? "the original stays as it was" : "the originals stay as they were"}.` }),
    made.signed ? el("span", { className: "note", textContent: "Keep the original too. Its digital signature doesn't count in the new file." }) : "",
    el("div", { className: "row" },
      el("button", { className: "quiet strong", textContent: `Show in ${view.fileManager}`, onclick: () => api.Reveal(made.name).catch(error => toast(String(error))) }),
      el("button", { className: "quiet", textContent: "Back to PDF tools", onclick: () => { job = null; draw(); } })))];
}

// Leaving a tool. A job that is running goes on, and its result is announced.
function leavePDF() {
  if (job?.stage === "pages") api.ClosePDF();
  if (job?.stage !== "working") job = null;
}

function stepBack() {
  if (job?.stage === "working") return api.StopPDF();
  if (job?.stage === "pages") { api.ClosePDF(); return enter("choose", { files: [] }); }
  if (!job) return goBack();
  job = null;
  draw();
}
