import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pluginId = process.argv[2];
if (!pluginId) {
  console.error("用法：node scripts/build-plugin.mjs <pluginId>");
  process.exit(1);
}
const pluginDir = join(root, "plugins", pluginId);
const manifest = JSON.parse(readFileSync(join(pluginDir, "manifest.json"), "utf8"));
const wasmPath = join(pluginDir, "plugin.wasm");
const build = spawnSync("go", ["build", "-buildmode=c-shared", "-gcflags=all=-d=checkptr=0", "-o", wasmPath, "."], {
  cwd: pluginDir,
  stdio: "inherit",
  env: { ...process.env, GOOS: "wasip1", GOARCH: "wasm" }
});
if (build.status !== 0) {
  process.exit(build.status ?? 1);
}

const releaseDir = join(root, "dist");
mkdirSync(releaseDir, { recursive: true });
const asset = `${pluginId}_v${manifest.version}.zip`;
const zipPath = join(releaseDir, asset);
rmSync(zipPath, { force: true });
const files = ["manifest.json", "plugin.wasm", "README.md", "icon.png", "ui/index.html"];
const pack = spawnSync("tar", ["-a", "-cf", zipPath, "-C", pluginDir, ...files], { stdio: "inherit" });
if (pack.status !== 0) {
  process.exit(pack.status ?? 1);
}
console.log(zipPath);
