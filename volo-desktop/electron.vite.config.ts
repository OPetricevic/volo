import { defineConfig, loadEnv } from "electron-vite";
import react from "@vitejs/plugin-react";
import { resolve } from "path";

// Modes that produce an installable build for real users/testers. They must point at a
// real HTTPS API; plain `electron-vite build|dev` keeps the localhost/placeholder fallback.
//   staging -> side-by-side install, no auto-update (see electron-builder.config.cjs)
//   release -> the production build
const STRICT_MODES = ["staging", "release"];

function requireApiUrl(mode: string, apiUrl: string | undefined) {
  if (!STRICT_MODES.includes(mode)) return;
  if (!apiUrl) {
    throw new Error(
      `VITE_API_URL is required for "${mode}" builds, e.g.\n` +
        `  PowerShell: $env:VITE_API_URL="https://api-staging.example.com"; npm run package:staging\n` +
        `  bash:       VITE_API_URL=https://api-staging.example.com npm run package:staging`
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

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, __dirname, "VITE_");
  requireApiUrl(mode, env.VITE_API_URL);

  return {
    main: {
      // Baked into the main process so a staging build can never auto-update from production.
      define: {
        __VOLO_CHANNEL__: JSON.stringify(mode),
        // Same default as src/renderer/config.ts: local API in dev, placeholder otherwise.
        __VOLO_API_URL__: JSON.stringify(
          env.VITE_API_URL || (mode === "development" ? "http://localhost:8080" : "https://api.volo.yourdomain.com")
        ),
      },
      build: {
        rollupOptions: {
          input: resolve(__dirname, "src/main/index.ts"),
        },
      },
    },
    preload: {
      build: {
        rollupOptions: {
          input: resolve(__dirname, "src/preload/index.ts"),
        },
      },
    },
    renderer: {
      root: "src/renderer",
      build: {
        rollupOptions: {
          input: resolve(__dirname, "src/renderer/index.html"),
        },
      },
      plugins: [react()],
      resolve: {
        alias: {
          "@": resolve(__dirname, "src/renderer"),
        },
      },
    },
  };
});
