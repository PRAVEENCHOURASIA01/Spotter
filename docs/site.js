const system = /Windows/.test(navigator.userAgent) ? "windows" : /Linux|X11/.test(navigator.userAgent) && !/Android/.test(navigator.userAgent) ? "linux" : "mac";
for (const id of [system, system + "-steps"]) {
  const node = document.getElementById(id);
  node.parentElement.prepend(node);
}
document.getElementById(system).classList.add("main");
const next = document.getElementById("next");
const titles = { mac: "Install it on your Mac", windows: "Using the Windows download", linux: "Install it on Linux" };
for (const id in titles) {
  document.getElementById(id).onclick = event => {
    if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    const steps = document.getElementById(id + "-steps").cloneNode(true);
    steps.querySelectorAll(".copy").forEach(button => button.textContent = "Copy");
    document.getElementById("next-title").textContent = titles[id];
    document.getElementById("next-steps").replaceChildren(...steps.children);
    if (typeof next.showModal === "function") next.showModal();
    else next.setAttribute("open", "");
    next.scrollTop = 0;
  };
}
next.lastElementChild.onclick = () => typeof next.close === "function" ? next.close() : next.removeAttribute("open");
document.addEventListener("click", async event => {
  if (!event.target.matches(".copy")) return;
  const code = event.target.previousElementSibling;
  getSelection().selectAllChildren(code);
  try {
    await navigator.clipboard.writeText(code.textContent);
    event.target.textContent = "Copied";
  } catch {
    event.target.textContent = system === "mac" ? "Press Command and C" : "Press Ctrl and C";
  }
  setTimeout(() => event.target.textContent = "Copy", 2500);
});

// The UPI ID that support goes to, the same as in frontend/app.js. While it is empty, the page never mentions support.
const upi = "9301650119@ybl";
if (upi) {
  document.getElementById("upi").textContent = upi;
  document.getElementById("code").src = "demo/support/any.svg";
  document.getElementById("support").hidden = false;
}

const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
const frame = document.getElementById("window");
const demo = document.getElementById("demo");
frame.classList.toggle("on-windows", system !== "mac");
document.getElementById("again").onclick = () => demo.contentWindow.location.reload();

// The app needs a wide window, so on small screens it is drawn full size and scaled down.
new ResizeObserver(([{ contentRect: { width } }]) => {
  const full = width < 620 ? 760 : Math.max(width, 1100);
  frame.style.setProperty("--full", `${full}px`);
  frame.style.setProperty("--scale", width / full);
}).observe(frame);

const scene = document.getElementById("scene");
const types = [
  { label: "Images", color: "#2f7fd1", face: "photo" }, { label: "PDFs", color: "#cf3f36", face: "PDF" },
  { label: "Audio", color: "#c23f83", face: "MP3" }, { label: "Zip files", color: "#94711c", face: "ZIP" },
];
const make = (tag, className, parent, text = "") => { const node = document.createElement(tag); node.className = className; node.textContent = text; parent.append(node); return node; };
const wait = ms => new Promise(done => setTimeout(done, ms));

types.forEach((type, i) => {
  const bin = make("div", "bin", scene);
  bin.style.cssText = `--kind: ${type.color}; left: ${i * 25}%`;
  make("i", "back", bin);
  type.count = make("b", "front", bin, "0");
  make("span", "", bin, type.label);
  type.bin = bin;
  type.total = 0;
});

let photos = 0;
const spots = [[4, 6], [30, 0], [57, 8], [80, 2], [14, 33], [43, 29], [70, 36]];
const chips = spots.map(([x, y], i) => {
  const chip = make("div", "chip", scene);
  chip.style.cssText = `left: ${x}%; top: ${y}%; --tilt: ${[-9, 6, -4, 11, 7, -7, 4][i]}deg; --beat: ${5 + i % 3}s; --late: ${-i * .9}s; --depth: ${.5 + i % 3 * .5}`;
  dress(chip, types[[0, 1, 2, 0, 3, 0, 1][i]]);
  chip.onclick = () => fly(chip);
  return chip;
});

function dress(chip, type) {
  chip.type = type;
  chip.replaceChildren();
  const face = make("div", type.face === "photo" ? `photo look${photos++ % 3}` : "sheet", chip, type.face === "photo" ? "" : type.face);
  face.style.setProperty("--kind", type.color);
}

async function fly(chip) {
  if (chip.busy) return;
  chip.busy = true;
  const { bin, count } = chip.type;
  const from = chip.getBoundingClientRect();
  const to = bin.getBoundingClientRect();
  const x = to.left + to.width / 2 - from.left - from.width / 2;
  const y = to.top + to.height * .3 - from.top - from.height / 2;
  bin.classList.add("open");
  await chip.animate([
    { transform: "none" },
    { transform: `translate(${x * .5}px, ${y * .15 - 46}px) rotate(${x > 0 ? 10 : -10}deg) scale(1.1)`, offset: .42, easing: "ease-in" },
    { transform: `translate(${x}px, ${y - 26}px) scale(.62)`, opacity: 1, offset: .86 },
    { transform: `translate(${x}px, ${y + 12}px) scale(.5)`, opacity: 0 },
  ], { duration: calm ? 1 : 1050, easing: "cubic-bezier(.35, 0, .3, 1)", fill: "forwards" }).finished;
  count.textContent = ++chip.type.total;
  bin.classList.remove("open");
  dress(chip, types[[0, 0, 1, 1, 2, 3][Math.floor(Math.random() * 6)]]);
  chip.getAnimations().forEach(animation => animation.cancel());
  await chip.animate([{ opacity: 0, transform: "translateY(-34px) scale(.7)" }, { opacity: 1, transform: "none" }], { duration: calm ? 1 : 500, easing: "ease-out" }).finished;
  chip.busy = false;
}

let watching = false;
new IntersectionObserver(([entry]) => watching = entry.isIntersecting).observe(scene);
(async () => {
  while (!calm) {
    await wait(1000);
    if (!watching || document.hidden) continue;
    const ready = chips.filter(chip => !chip.busy);
    if (ready.length) fly(ready[Math.floor(Math.random() * ready.length)]);
  }
})();
if (!calm) addEventListener("pointermove", event => {
  scene.style.setProperty("--x", (event.clientX / innerWidth - .5) * -26 + "px");
  scene.style.setProperty("--y", (event.clientY / innerHeight - .5) * -18 + "px");
}, { passive: true });
