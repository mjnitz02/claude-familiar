# /// script
# dependencies = ["pillow", "numpy"]
# ///
"""Build review sheets and a framing report for one outfit in a test round.

    uv run --no-project sheet.py round1 default

Each row is one expression and each column is one seed, cropped to the upper
body. The report compares each figure's position with the round's median, so
jumps in scale or foot position stand out.
"""

import sys
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw

ROOT = Path(__file__).parent
BACKGROUND = (70, 76, 92, 255)
CELL = (480, 500)
ROWS = 4


def load_clean(path):
    """Snap nearly clear pixels to clear and nearly solid ones to solid."""
    image = Image.open(path).convert("RGBA")
    image.putalpha(image.getchannel("A").point(lambda a: 0 if a <= 8 else 255 if a >= 247 else a))
    return image


def main():
    run, outfit = sys.argv[1:3]
    base = ROOT / "images/tests" / run
    order = [line.split(":", 1)[0].strip() for line in (base / "prompts.txt").read_text().splitlines() if line.strip()]
    files = {name: sorted((base / outfit / name).glob("*.png")) for name in order}
    files = {name: paths for name, paths in files.items() if paths}
    columns = max(len(paths) for paths in files.values())

    boxes = {}
    names = list(files)
    for start in range(0, len(names), ROWS):
        group = names[start:start + ROWS]
        sheet = Image.new("RGB", (CELL[0] * columns, CELL[1] * len(group)), BACKGROUND[:3])
        for row, name in enumerate(group):
            for column, path in enumerate(files[name]):
                image = load_clean(path)
                solid = np.argwhere(np.array(image.getchannel("A")) > 128)
                boxes[path] = (solid[:, 0].min(), solid[:, 0].max()) if len(solid) else (0, 0)
                page = Image.new("RGBA", image.size, BACKGROUND)
                page.alpha_composite(image)
                w, h = image.size
                crop = page.convert("RGB").crop((int(w * 0.13), int(h * 0.02), int(w * 0.87), int(h * 0.605)))
                cell = crop.resize(CELL, Image.LANCZOS)
                ImageDraw.Draw(cell).text((8, 6), f"{name} {path.stem.split('_')[1]}", fill="white")
                sheet.paste(cell, (column * CELL[0], row * CELL[1]))
        out = base / f"sheet_{outfit}_{start // ROWS + 1:02d}.png"
        sheet.save(out)
        print(out.relative_to(ROOT), ", ".join(group))

    top, bottom = np.median(np.array(list(boxes.values())), axis=0)
    print(f"{len(boxes)} images; median head top {top:.0f}px, feet {bottom:.0f}px")
    for path, (t, b) in boxes.items():
        if abs(b - bottom) > 8 or abs(t - top) > 25:
            print(f"  {path.parent.name}/{path.stem}: head {t - top:+.0f}px, feet {b - bottom:+.0f}px")


if __name__ == "__main__":
    main()
