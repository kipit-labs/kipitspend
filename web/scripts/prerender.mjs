// Renders the home page after both Vite builds: dist/home.<lang>.html, and dist/home.<lang>.open.html with the links to
// sign up, which the server serves while registration is open (internal/delivery/http/home.go).
import { readFile, rm, writeFile } from "node:fs/promises";

const { render, languages } = await import("../dist-ssr/entry-server.js");
const at = (path) => new URL(`../${path}`, import.meta.url);
const template = await readFile(at("dist/home.html"), "utf8");
if (!template.includes("<!--home-->")) throw new Error("dist/home.html has no <!--home--> placeholder");
if (/<script[^>]+type="module"/.test(template)) throw new Error("dist/home.html loads a module: the home page ships none");

const metaOf = async (lang) => JSON.parse(await readFile(at(`src/locales/${lang}.json`), "utf8")).home.meta;
const english = await metaOf("en");

for (const lang of languages) {
  const meta = await metaOf(lang);
  let page = template.replace('<html lang="en">', `<html lang="${lang}">`);
  // The template's head is written in English: this language's text takes its place.
  for (const key of Object.keys(english)) {
    if (!page.includes(english[key])) throw new Error(`home.html does not contain home.meta.${key} from en.json`);
    page = page.replaceAll(english[key], meta[key]);
  }
  for (const open of [false, true])
    await writeFile(at(`dist/home.${lang}${open ? ".open" : ""}.html`), page.replace("<!--home-->", () => render(lang, open)));
}
await rm(at("dist/home.html"));
await rm(at("dist-ssr"), { recursive: true });
