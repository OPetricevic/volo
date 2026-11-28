// Builds volo-extension-<version>.zip from dist/ for upload to the Chrome Web Store.
// Usage: npm run package            (release build -> Web Store zip)
//        npm run package:staging    (staging build -> zip for testers)
import AdmZip from "adm-zip";
import { readFileSync, existsSync, mkdirSync, readdirSync, statSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const dist = join(root, "dist");
const manifest = JSON.parse(readFileSync(join(dist, "manifest.json"), "utf8"));
const pkg = JSON.parse(readFileSync(join(root, "package.json"), "utf8"));

if (manifest.version !== pkg.version) {
  console.error(`Version mismatch: manifest ${manifest.version} vs package.json ${pkg.version}`);
  process.exit(1);
}
for (const f of ["background.js", "content.js", "src/popup/index.html", "icons/icon-128.png"]) {
  if (!existsSync(join(dist, f))) {
    console.error(`dist/ is missing ${f} — run the build first`);
    process.exit(1);
  }
}

// Safety net: a store/staging zip must never contain a localhost API URL.
function* walk(dir) {
  for (const f of readdirSync(dir)) {
    const p = join(dir, f);
    if (statSync(p).isDirectory()) yield* walk(p);
    else yield p;
  }
}
for (const file of walk(dist)) {
  if (!file.endsWith(".js")) continue;
  if (/localhost:8080|127\.0\.0\.1:8080/.test(readFileSync(file, "utf8"))) {
    console.error(`Refusing to package: ${file} still references a localhost API URL. Build with VITE_API_URL set.`);
    process.exit(1);
  }
}

const staging = process.argv.includes("--staging");
if (staging && !manifest.key) {
  console.error("Staging package must carry the staging manifest key (build with --mode staging).");
  process.exit(1);
}
if (!staging && manifest.key) {
  console.error("Release package must NOT contain a manifest key (the Web Store assigns the ID).");
  process.exit(1);
}

const releaseDir = join(root, "release");
mkdirSync(releaseDir, { recursive: true });
const out = join(releaseDir, `volo-extension${staging ? "-staging" : ""}-${manifest.version}.zip`);

const zip = new AdmZip();
zip.addLocalFolder(dist); // manifest.json ends up at the zip root, as the store requires
zip.writeZip(out);
console.log(`Wrote ${out} (${zip.getEntries().length} entries)`);
