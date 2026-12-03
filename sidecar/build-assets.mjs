// Make the sidecar's display images: WebP copies, cleaned, of PNGs or JPEGs.
//   node sidecar/build-assets.mjs <dest> <src>...
// A src file becomes <dest>/<name>.webp; a src folder becomes <dest>/<folder>/..., subfolders
// kept. Generator names like 896x1184_seed3_alpha.png shorten to seed3.webp.
//   node sidecar/build-assets.mjs sidecar/assets/set_female images/tests/set1/{default,casual,builder}
//
// The conversion is character-expression-generator's toExportWebp, imported as is: cleanPixels
// (snap near-clear/near-solid alpha, paint over Qwen's hidden purple) then WebP q90 at full size.
// Its sharp comes from that repo's node_modules, so this repo has no package.json.
import { mkdir, readdir, stat, writeFile } from "node:fs/promises";
import { basename, dirname, extname, join, relative } from "node:path";

const generator = process.env.EXPRESSION_GENERATOR ?? `${process.env.HOME}/workspaces/character-expression-generator`;
const { toExportWebp } = await import(`${generator}/src/images.js`);

const [dest, ...srcs] = process.argv.slice(2);
if (!dest || !srcs.length) {
  console.error("usage: node sidecar/build-assets.mjs <dest> <src>...");
  process.exit(2);
}

const isImage = (p) => /\.(png|jpe?g)$/i.test(p);
const outName = (p) => {
  const stem = basename(p, extname(p));
  return `${stem.match(/_(seed\d+)_/)?.[1] ?? stem}.webp`;
};

async function* walk(dir) {
  for (const e of await readdir(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) yield* walk(p);
    else if (isImage(p)) yield p;
  }
}

const jobs = []; // [src, out]
for (const src of srcs) {
  if ((await stat(src)).isDirectory()) {
    for await (const p of walk(src)) jobs.push([p, join(dest, basename(src), dirname(relative(src, p)), outName(p))]);
  } else {
    jobs.push([src, join(dest, outName(src))]);
  }
}

let bytes = 0;
for (let n = 0; n < jobs.length; n += 8) {
  await Promise.all(
    jobs.slice(n, n + 8).map(async ([src, out]) => {
      const webp = await toExportWebp(src);
      await mkdir(dirname(out), { recursive: true });
      await writeFile(out, webp);
      bytes += webp.length;
    }),
  );
}
console.log(`${jobs.length} images -> ${dest} (${(bytes / 1048576).toFixed(1)} MB)`);
