// Builds volo-extension-<version>.zip from dist/ for upload to the Chrome Web Store.
// Usage: npm run package   (runs the production build first)
import AdmZip from "adm-zip";
import { readFileSync, existsSync, mkdirSync } from "node:fs";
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

const releaseDir = join(root, "release");
mkdirSync(releaseDir, { recursive: true });
const out = join(releaseDir, `volo-extension-${manifest.version}.zip`);

const zip = new AdmZip();
zip.addLocalFolder(dist); // manifest.json ends up at the zip root, as the store requires
zip.writeZip(out);
console.log(`Wrote ${out} (${zip.getEntries().length} entries)`);
