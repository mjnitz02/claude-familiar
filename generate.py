"""Generate expression images with sd-server on the VM (start ./server.sh first).

    uv run generate.py default joy
    uv run generate.py default joy grief --seeds 1 2 3
    uv run generate.py casual joy --transparent --size 1792x2400
    uv run generate.py default all --seeds 1 2 3 4 --transparent --run round1

--run saves to images/tests/<run>/ with a copy of prompts.txt, so each test round
stays tied to the prompts that made it.

Written from the sd-server API docs for release master-1158-b3319c0.
"""

import argparse
import base64
import json
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).parent
SERVER = "http://127.0.0.1:1234"

# Qwen-Image-2.1 Turbo's fixed 8-step schedule, from the stable-diffusion.cpp docs.
TURBO_SIGMAS = [1.0, 0.978453, 0.95418, 0.926626, 0.89508, 0.845148, 0.704534, 0.414568, 0.0]

KEEP = (
    "Keep the same face, hair, outfit, accessories, art style, camera, scale and "
    "foot position. Full body in frame."
)


def load_prompts():
    prompts = {}
    for line in (ROOT / "prompts.txt").read_text().splitlines():
        if line.strip():
            name, text = line.split(":", 1)
            prompts[name.strip()] = text.strip().replace("Change her express to", "Change her expression to")
    return prompts


def build_prompt(text, transparent):
    if transparent:
        # Wording the model's docs recommend for alpha output.
        return (
            f"This is an RGBA image with transparency. {text} {KEEP} "
            "The image has alpha channel and the background is transparent."
        )
    return f"{text} {KEEP} Keep the same plain background."


def call(path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    request = urllib.request.Request(SERVER + path, data=data, headers={"Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(request, timeout=60) as response:
            return json.load(response)
    except urllib.error.HTTPError as e:
        raise SystemExit(f"{path}: HTTP {e.code}: {e.read().decode(errors='replace')}")
    except urllib.error.URLError as e:
        raise SystemExit(f"Can't reach {SERVER} ({e.reason}). Is ./server.sh running?")


def generate(body):
    """Submit one job, wait for it, and return (image bytes, seconds)."""
    job = call("/sdcpp/v1/img_gen", body)
    while job["status"] in ("queued", "generating"):
        time.sleep(1)
        job = call(f"/sdcpp/v1/jobs/{job['id']}")
    if job["status"] != "completed":
        raise SystemExit(f"Job {job['status']}: {job['error']}")
    image = base64.b64decode(job["result"]["images"][0]["b64_json"])
    return image, (job["completed"] - job["started"]) / 1000


def main():
    prompts = load_prompts()
    parser = argparse.ArgumentParser()
    parser.add_argument("outfit", help="uses images/claude_<outfit>.jpeg")
    parser.add_argument("expressions", nargs="+", choices=["all", *sorted(prompts)], metavar="expression",
                        help="one or more names from prompts.txt, or all")
    parser.add_argument("--seeds", nargs="+", type=int, default=[42])
    parser.add_argument("--size", default="896x1184", help="WIDTHxHEIGHT, both divisible by 32")
    parser.add_argument("--transparent", action="store_true")
    parser.add_argument("--run", help="save as a test round in images/tests/<run>/")
    parser.add_argument("--dry-run", action="store_true", help="print prompts and paths only")
    args = parser.parse_args()

    width, height = map(int, args.size.split("x"))
    if width % 32 or height % 32:
        parser.error("width and height must be divisible by 32")
    reference = base64.b64encode((ROOT / f"images/claude_{args.outfit}.jpeg").read_bytes()).decode()

    if "all" in args.expressions:
        args.expressions = list(prompts)

    base = ROOT / "images/generated"
    if args.run:
        base = ROOT / "images/tests" / args.run
        snapshot = base / "prompts.txt"
        current = (ROOT / "prompts.txt").read_text()
        if snapshot.exists() and snapshot.read_text() != current:
            parser.error(f"prompts.txt has changed since {args.run} started; use a new --run name")
        if not args.dry_run:
            base.mkdir(parents=True, exist_ok=True)
            snapshot.write_text(current)

    for expression in args.expressions:
        prompt = build_prompt(prompts[expression], args.transparent)
        for seed in args.seeds:
            suffix = "_alpha" if args.transparent else ""
            out = base / f"{args.outfit}/{expression}/{args.size}_seed{seed}{suffix}.png"
            label = out.relative_to(ROOT)
            if args.dry_run:
                print(f"{label}\n  {prompt}")
                continue
            if out.exists():
                print(f"{label}: already exists, skipped")
                continue
            image, seconds = generate({
                "prompt": prompt,
                "width": width,
                "height": height,
                "seed": seed,
                "ref_images": [reference],
                "sample_params": {
                    "sample_method": "euler",
                    "sample_steps": len(TURBO_SIGMAS) - 1,
                    "custom_sigmas": TURBO_SIGMAS,
                    "guidance": {"txt_cfg": 1.0},
                },
                "output_format": "png",
            })
            out.parent.mkdir(parents=True, exist_ok=True)
            out.write_bytes(image)
            print(f"{label}: {seconds:.1f}s", flush=True)


if __name__ == "__main__":
    main()
