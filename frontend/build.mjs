// Baut dist/index.html: Oberfläche mit eingebetteter Planungslogik, ohne Bundler.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const html = readFileSync(join(here, "src/index.html"), "utf8");
const core = readFileSync(join(here, "src/core.js"), "utf8");
if (!html.includes("<!--CORE-->")) throw new Error("Marker <!--CORE--> fehlt in src/index.html");
mkdirSync(join(here, "dist"), { recursive: true });
writeFileSync(join(here, "dist/index.html"), html.replace("<!--CORE-->", () => `<script>${core}</script>`));
console.log("dist/index.html gebaut");
