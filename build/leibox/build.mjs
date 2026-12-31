// Rebuild the self-contained, offline module from this directory.
import { build } from "esbuild";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL(".", import.meta.url));
const license = name => readFileSync(root + "node_modules/" + name + "/LICENSE", "utf8").trim();
const notices = [
  "LeiBox · Bot Avatars and Thinking Orbs · see build/leibox",
  "bot-avatars, thinking-orbs\n" + license("bot-avatars"),
  "preact\n" + license("preact"),
];
await build({
  absWorkingDir: root,
  entryPoints: ["scenes.jsx"],
  outfile: "../../internal/gui/assets/vendor/leibox/scenes.js",
  bundle: true,
  target: "safari15",
  format: "esm",
  minify: true,
  jsx: "automatic",
  jsxImportSource: "preact",
  alias: { "react/jsx-runtime": "preact/jsx-runtime", react: "preact/compat" },
  banner: { js: "/*!\n" + notices.join("\n\n") + "\n*/" },
});
