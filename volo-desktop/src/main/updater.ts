import { app } from "electron";
import electronUpdater from "electron-updater";

const { autoUpdater } = electronUpdater;

/**
 * Auto-updater using electron-updater (works with the NSIS installer that
 * electron-builder produces). It reads latest.yml from the GitHub Release
 * configured under `build.publish` in package.json.
 * Updates download in the background and install when the app quits.
 */
export function initAutoUpdater() {
  // Only in production (packaged app)
  if (!app.isPackaged) return;

  // Staging builds are installed side by side with production and must never pull
  // production releases (they have no publish target either; this is belt and braces).
  if (__VOLO_CHANNEL__ === "staging") {
    console.log("[Updater] Disabled on the staging channel");
    return;
  }

  autoUpdater.autoDownload = true;
  autoUpdater.autoInstallOnAppQuit = true;

  const check = () => {
    autoUpdater.checkForUpdates().catch((err: Error) => {
      console.error("[Updater] Check failed:", err.message);
    });
  };

  // Check on startup (after 10s delay to not block launch), then every 4 hours
  setTimeout(check, 10_000);
  setInterval(check, 4 * 60 * 60 * 1000);

  autoUpdater.on("update-available", (info) => {
    console.log("[Updater] Update available:", info.version);
  });

  autoUpdater.on("update-downloaded", (info) => {
    console.log("[Updater] Update", info.version, "downloaded, will install on quit");
  });

  autoUpdater.on("error", (err: Error) => {
    console.error("[Updater] Error:", err.message);
  });
}
