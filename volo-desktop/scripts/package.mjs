// Builds the desktop installer for a channel.
//
//   npm run package:staging   -> Volo-Staging-Setup-<v>.exe (side-by-side, no auto-update)
//   npm run package:release   -> Volo-Setup-<v>.exe (production; add --publish to upload to GitHub)
//
// VITE_API_URL is required (https, not localhost) and is baked into the app.
// Extra arguments after the channel are passed to electron-builder, e.g.
//   node scripts/package.mjs staging -c.win.signAndEditExecutable=false
import { spawnSync } from "node:child_process";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const [channel, ...extra] = process.argv.slice(2);

if (!["staging", "release"].includes(channel)) {
  console.error("Usage: node scripts/package.mjs <staging|release> [electron-builder args]");
  process.exit(2);
}

const env = { ...process.env, VOLO_CHANNEL: channel === "staging" ? "staging" : "release" };

function run(cmd, args) {
  console.log(`\n> ${cmd} ${args.join(" ")}`);
  const r = spawnSync(cmd, args, { cwd: root, env, stdio: "inherit", shell: process.platform === "win32" });
  if (r.status !== 0) process.exit(r.status ?? 1);
}

// electron-vite validates VITE_API_URL for these modes and fails with a clear message.
run("npx", ["electron-vite", "build", "--mode", channel]);
run("npx", ["electron-builder", "--config", "electron-builder.config.cjs", "--win", "--x64", ...(channel === "staging" ? ["--publish", "never"] : []), ...extra]);
