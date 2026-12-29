// The reader of receipts' engine and models, 21 MB, are kept gzipped in the binary, and served so (embed.go).
import { readdir, readFile, rm, writeFile } from "node:fs/promises";
import { gzipSync } from "node:zlib";

const assets = new URL("../dist/assets/", import.meta.url);
const big = (await readdir(assets)).filter((f) => /\.(wasm|ort)$/.test(f));
if (big.length !== 3) throw new Error(`expected the engine and its two models in dist/assets, found: ${big}`);
for (const f of big) {
  await writeFile(new URL(`${f}.gz`, assets), gzipSync(await readFile(new URL(f, assets)), { level: 9 }));
  await rm(new URL(f, assets));
}
