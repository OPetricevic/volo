import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";
import { resolve } from "path";
import { copyFileSync, mkdirSync, existsSync, readdirSync, readFileSync, writeFileSync } from "fs";

// Modes that produce an installable build for real users/testers. They must point at a
// real HTTPS API; plain `vite build` (dev) keeps the localhost fallback.
const STRICT_MODES = ["staging", "release"];

function requireApiUrl(mode: string, apiUrl: string | undefined) {
  if (!STRICT_MODES.includes(mode)) return;
  if (!apiUrl) {
    throw new Error(
      `VITE_API_URL is required for "${mode}" builds, e.g.\n` +
        `  PowerShell: $env:VITE_API_URL="https://api-staging.example.com"; npm run build:staging\n` +
        `  bash:       VITE_API_URL=https://api-staging.example.com npm run build:staging`
    );
  }
  let url: URL;
  try {
    url = new URL(apiUrl);
  } catch {
    throw new Error(`VITE_API_URL is not a valid URL: ${apiUrl}`);
  }
  if (url.protocol !== "https:") {
    throw new Error(`VITE_API_URL must be https:// for "${mode}" builds (got ${apiUrl})`);
  }
  if (/^(localhost|127\.|0\.0\.0\.0|\[::1\])/.test(url.hostname)) {
    throw new Error(`VITE_API_URL must not point at localhost for "${mode}" builds (got ${apiUrl})`);
  }
}

// Plugin to copy manifest.json and icons to dist after build.
// Staging builds get a fixed public key (stable extension ID for CORS allow-listing)
// and a distinguishing name so they can be installed next to the production extension.
function copyExtensionFiles(mode: string) {
  return {
    name: "copy-extension-files",
    closeBundle() {
      const manifest = JSON.parse(readFileSync(resolve(__dirname, "public/manifest.json"), "utf8"));
      if (mode === "staging") {
        manifest.key = readFileSync(resolve(__dirname, "staging-extension-key.pub"), "utf8").trim();
        manifest.name = `${manifest.name} (Staging)`;
      }
      writeFileSync(resolve(__dirname, "dist/manifest.json"), JSON.stringify(manifest, null, 4) + "\n");

      const iconsDir = resolve(__dirname, "public/icons");
      const distIcons = resolve(__dirname, "dist/icons");
      if (!existsSync(distIcons)) mkdirSync(distIcons, { recursive: true });
      for (const file of readdirSync(iconsDir)) {
        if (file.endsWith(".png")) {
          copyFileSync(resolve(iconsDir, file), resolve(distIcons, file));
        }
      }
    },
  };
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, __dirname, "VITE_");
  requireApiUrl(mode, env.VITE_API_URL);

  return {
    plugins: [react(), copyExtensionFiles(mode)],
    resolve: {
      alias: {
        "@": resolve(__dirname, "src"),
      },
    },
    build: {
      outDir: "dist",
      emptyOutDir: true,
      rollupOptions: {
        input: {
          popup: resolve(__dirname, "src/popup/index.html"),
          background: resolve(__dirname, "src/background/service-worker.ts"),
          content: resolve(__dirname, "src/content/content.ts"),
        },
        output: {
          entryFileNames: "[name].js",
          chunkFileNames: "chunks/[name].[hash].js",
          assetFileNames: "assets/[name].[ext]",
        },
      },
    },
  };
});
