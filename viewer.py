# /// script
# dependencies = ["pillow"]
# ///
"""Build viewer.html, a local page for browsing every generated image.

    uv run --no-project viewer.py && open viewer.html

Run it again after generating more images. Thumbnails are cached in images/thumbs/.
"""

import json
import re
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.parse import quote

from PIL import Image

ROOT = Path(__file__).parent
THUMBS = ROOT / "images/thumbs"
NAME = re.compile(r"(?P<size>\d+x\d+)_seed(?P<seed>\d+)(?P<alpha>_alpha)?\.png$")


def find_images():
    """Yield (run, path) for test rounds and for one-off images."""
    for path in (ROOT / "images/tests").glob("*/*/*/*.png"):
        yield path.relative_to(ROOT / "images/tests").parts[0], path
    for path in (ROOT / "images/generated").glob("*/*/*.png"):
        yield "generated", path


def make_thumb(path):
    thumb = (THUMBS / path.relative_to(ROOT / "images")).with_suffix(".webp")
    if not thumb.exists() or thumb.stat().st_mtime < path.stat().st_mtime:
        thumb.parent.mkdir(parents=True, exist_ok=True)
        image = Image.open(path).convert("RGBA")
        image.thumbnail((360, 480), Image.LANCZOS)
        image.save(thumb, quality=85)
    return thumb


def main():
    found = []
    for run, path in find_images():
        match = NAME.match(path.name)
        if match:
            found.append((run, path, match))
    with ThreadPoolExecutor() as pool:
        thumbs = list(pool.map(make_thumb, [path for _, path, _ in found]))

    # The newest test round for each outfit and expression holds its current prompt.
    newest = {}
    for run, path, _ in found:
        if run != "generated":
            key = (path.parts[-3], path.parts[-2])
            newest[key] = max(newest.get(key, (0, "")), (path.stat().st_mtime, run))

    images = []
    for (run, path, match), thumb in zip(found, thumbs):
        outfit, expression = path.parts[-3], path.parts[-2]
        images.append({
            "path": str(path.relative_to(ROOT)),
            "src": quote(str(path.relative_to(ROOT))),
            "thumb": quote(str(thumb.relative_to(ROOT))),
            "run": run,
            "outfit": outfit,
            "expression": expression,
            "seed": int(match["seed"]),
            "note": " ".join(filter(None, [match["size"], "transparent" if match["alpha"] else ""])),
            "latest": run != "generated" and newest[outfit, expression][1] == run,
        })
    outfits = ["default", "casual", "builder"]
    images.sort(key=lambda i: (
        i["expression"],
        outfits.index(i["outfit"]) if i["outfit"] in outfits else len(outfits), i["outfit"],
        i["run"], i["seed"], i["note"],
    ))

    data = json.dumps(images).replace("<", "\\u003c")
    (ROOT / "viewer.html").write_text(PAGE.replace("__IMAGES__", data))
    print(f"viewer.html: {len(images)} images, {sum(i['latest'] for i in images)} from the latest prompts")


PAGE = r"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Expression viewer</title>
<style>
  :root { --bg: #22252d; --size: 180px; color-scheme: dark; }
  * { box-sizing: border-box; }
  body { margin: 0; background: #15171c; color: #e7e8ec; font: 14px/1.4 system-ui, sans-serif; }
  header { position: sticky; top: 0; z-index: 1; display: flex; flex-wrap: wrap; gap: 8px 12px;
           align-items: center; padding: 10px 16px; background: #1c1f26; border-bottom: 1px solid #343945; }
  label { display: inline-flex; gap: 6px; align-items: center; color: #b3b8c5; }
  select, button { font: inherit; color: #e7e8ec; background: #2a2f3a; border: 1px solid #434a59;
                   border-radius: 6px; padding: 4px 8px; }
  button { cursor: pointer; }
  button:hover { background: #363d4b; }
  :focus-visible { outline: 2px solid #f08a4b; outline-offset: 2px; }
  #count { margin-left: auto; color: #b3b8c5; font-variant-numeric: tabular-nums; }
  main { padding: 0 16px 40px; }
  h2 { margin: 22px 0 8px; font-size: 16px; text-transform: capitalize; }
  .grid { display: grid; gap: 8px; grid-template-columns: repeat(auto-fill, minmax(var(--size), 1fr)); }
  .card { padding: 0; overflow: hidden; text-align: left; background: #1c1f26; border: 2px solid transparent; }
  .card img { display: block; width: 100%; aspect-ratio: 896 / 1184; object-fit: contain; background: var(--bg); }
  .card span { display: block; padding: 4px 8px 6px; font-size: 12px; color: #b3b8c5; }
  .card.flagged { border-color: #ff5f57; }
  .card.flagged span::before { content: "⚑ "; color: #ff5f57; }
  #empty { padding: 60px 0; text-align: center; color: #b3b8c5; }
  dialog { width: 100vw; height: 100dvh; max-width: none; max-height: none; padding: 0; border: 0;
           background: #15171c; color: inherit; }
  dialog[open] { display: flex; flex-direction: column; }
  #bar { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; padding: 8px 16px; background: #1c1f26; }
  #caption { flex: 1; min-width: 200px; }
  #flag.on { background: #8f2d2a; border-color: #ff5f57; }
  #stage { flex: 1; min-height: 0; overflow: auto; display: flex; background: var(--bg); }
  #full { flex: none; margin: auto; max-width: 100%; max-height: 100%; cursor: zoom-in; }
  #stage.zoomed #full { max-width: none; max-height: none; width: 1792px; cursor: zoom-out; }
</style>
</head>
<body>
<header>
  <label>Show <select id="run"></select></label>
  <label>Outfit <select id="outfit"></select></label>
  <label>Expression <select id="expression"></select></label>
  <label>Seed <select id="seed"></select></label>
  <label>Background
    <select id="bg">
      <option value="#22252d">Dark</option>
      <option value="#ffffff">White</option>
      <option value="#7a7f8c">Gray</option>
      <option value="#a539d1">Purple</option>
      <option value="#19b35a">Green</option>
      <option value="repeating-conic-gradient(#555 0 25%, #777 0 50%) 0 0 / 24px 24px">Checkerboard</option>
    </select>
  </label>
  <label>Size <input id="size" type="range" min="120" max="420" value="180"></label>
  <label><input id="flaggedOnly" type="checkbox"> Flagged only</label>
  <button id="copy">Copy flagged list</button>
  <span id="count" role="status"></span>
</header>
<main id="main"></main>

<dialog id="dialog" aria-label="Full-size image">
  <div id="bar">
    <span id="caption"></span>
    <button id="prev" title="Left arrow">← Previous</button>
    <button id="next" title="Right arrow">Next →</button>
    <button id="flag" title="F">Flag (F)</button>
    <button id="zoom" title="Z">Zoom (Z)</button>
    <button id="close" title="Esc">Close (Esc)</button>
  </div>
  <div id="stage"><img id="full" alt=""></div>
</dialog>

<script>
const IMAGES = __IMAGES__;
const $ = id => document.getElementById(id);
const KEY = "expression-viewer-flags";
let flags = new Set();
try { flags = new Set(JSON.parse(localStorage.getItem(KEY) || "[]")); } catch {}
let shown = [], index = 0;

const unique = key => [...new Set(IMAGES.map(i => i[key]))]
  .sort((a, b) => String(a).localeCompare(String(b), undefined, { numeric: true }));
function fill(id, options) {
  for (const [value, text] of options) $(id).add(new Option(text, value));
}
fill("run", [["latest", "Latest prompts"], ["all", "Everything"], ...unique("run").map(r => [r, r])]);
fill("outfit", [["", "All"], ...unique("outfit").map(v => [v, v])]);
fill("expression", [["", "All"], ...unique("expression").map(v => [v, v])]);
fill("seed", [["", "All"], ...unique("seed").map(v => [v, v])]);

const label = i => `${i.outfit} · seed ${i.seed} · ${i.run}`;

function updateCount() {
  $("count").textContent = `${shown.length} images · ${shown.filter(i => flags.has(i.path)).length} flagged`;
}

function render() {
  const run = $("run").value;
  shown = IMAGES.filter(i =>
    (run === "all" || (run === "latest" ? i.latest : i.run === run)) &&
    ["outfit", "expression", "seed"].every(k => !$(k).value || String(i[k]) === $(k).value) &&
    (!$("flaggedOnly").checked || flags.has(i.path)));
  $("main").replaceChildren();
  let group = null, grid;
  shown.forEach((image, n) => {
    if (image.expression !== group) {
      group = image.expression;
      const heading = document.createElement("h2");
      heading.textContent = group;
      grid = document.createElement("div");
      grid.className = "grid";
      $("main").append(heading, grid);
    }
    const card = document.createElement("button");
    card.className = "card" + (flags.has(image.path) ? " flagged" : "");
    card.dataset.path = image.path;
    card.title = image.note;
    const img = document.createElement("img");
    img.loading = "lazy";
    img.alt = `${image.expression}, ${label(image)}`;
    img.src = image.thumb;
    const text = document.createElement("span");
    text.textContent = label(image);
    card.append(img, text);
    card.onclick = () => show(n);
    grid.append(card);
  });
  if (!shown.length) {
    const empty = document.createElement("p");
    empty.id = "empty";
    empty.textContent = "No images match these filters.";
    $("main").append(empty);
  }
  updateCount();
}

function show(n) {
  index = (n + shown.length) % shown.length;
  const image = shown[index];
  $("full").src = image.src;
  $("full").alt = `${image.expression}, ${label(image)}`;
  $("caption").textContent = `${image.expression} · ${label(image)} · ${image.note} (${index + 1}/${shown.length})`;
  updateFlag();
  for (const step of [1, -1]) new Image().src = shown[(index + step + shown.length) % shown.length].src;
  if (!$("dialog").open) $("dialog").showModal();
}

function updateFlag() {
  const on = flags.has(shown[index].path);
  $("flag").classList.toggle("on", on);
  $("flag").setAttribute("aria-pressed", on);
  $("flag").textContent = on ? "⚑ Flagged (F)" : "Flag (F)";
}

function toggleFlag() {
  const path = shown[index].path;
  if (!flags.delete(path)) flags.add(path);
  try { localStorage.setItem(KEY, JSON.stringify([...flags])); } catch {}
  for (const card of document.querySelectorAll(".card")) {
    if (card.dataset.path === path) card.classList.toggle("flagged", flags.has(path));
  }
  updateFlag();
  updateCount();
}

function toggleZoom(event) {
  const stage = $("stage"), box = $("full").getBoundingClientRect();
  // Zoom toward the click, or toward her face when using the keyboard.
  const x = event?.target === $("full") ? (event.clientX - box.left) / box.width : 0.5;
  const y = event?.target === $("full") ? (event.clientY - box.top) / box.height : 0.2;
  if (stage.classList.toggle("zoomed")) {
    stage.scrollLeft = x * $("full").offsetWidth - stage.clientWidth / 2;
    stage.scrollTop = y * $("full").offsetHeight - stage.clientHeight / 2;
  }
}

for (const id of ["run", "outfit", "expression", "seed", "flaggedOnly"]) $(id).onchange = render;
$("bg").onchange = () => document.documentElement.style.setProperty("--bg", $("bg").value);
$("size").oninput = () => document.documentElement.style.setProperty("--size", $("size").value + "px");
$("prev").onclick = () => show(index - 1);
$("next").onclick = () => show(index + 1);
$("flag").onclick = toggleFlag;
$("zoom").onclick = toggleZoom;
$("full").onclick = toggleZoom;
$("close").onclick = () => $("dialog").close();
// Refresh on close so "Flagged only" drops anything just unflagged.
$("dialog").onclose = () => { if ($("flaggedOnly").checked) render(); };

document.addEventListener("keydown", event => {
  if (!$("dialog").open || event.metaKey || event.ctrlKey || event.altKey) return;
  const action = {
    ArrowLeft: () => show(index - 1),
    ArrowRight: () => show(index + 1),
    f: toggleFlag,
    z: toggleZoom,
  }[event.key.length === 1 ? event.key.toLowerCase() : event.key];
  if (action) { event.preventDefault(); action(); }
});

$("copy").onclick = async () => {
  const list = shown.filter(i => flags.has(i.path)).map(i => i.path).join("\n");
  let message = "Nothing flagged in this view";
  if (list) {
    try { await navigator.clipboard.writeText(list); message = "Copied!"; }
    catch { prompt("Copy this list:", list); message = "Copy flagged list"; }
  }
  $("copy").textContent = message;
  setTimeout(() => { $("copy").textContent = "Copy flagged list"; }, 1500);
};

render();
</script>
</body>
</html>
"""


if __name__ == "__main__":
    main()
