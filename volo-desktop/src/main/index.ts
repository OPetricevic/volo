import {
  app,
  BrowserWindow,
  Tray,
  Menu,
  globalShortcut,
  ipcMain,
  nativeImage,
  net,
  safeStorage,
  shell,
} from "electron";
import fs from "fs";
import { randomUUID } from "crypto";
import { join } from "path";
import { OllamaManager } from "./ollama";
import { initAutoUpdater } from "./updater";
import { validateApiRequest, type FetchFn } from "./apiProxy";
import { createApiSession } from "./apiSession";
import { createTokenStore } from "./tokenStore";

let mainWindow: BrowserWindow | null = null;
let tray: Tray | null = null;
let ollamaManager: OllamaManager;
let isQuitting = false;

// Single instance lock
const gotLock = app.requestSingleInstanceLock();
if (!gotLock) {
  app.quit();
}

app.on("second-instance", () => {
  if (mainWindow) {
    if (mainWindow.isMinimized()) mainWindow.restore();
    mainWindow.focus();
  }
});

app.whenReady().then(() => {
  createWindow();
  createTray();
  registerShortcuts();
  initAutoUpdater();
  ollamaManager = new OllamaManager();
  ollamaManager.initialize().catch((err) => {
    console.error("[Ollama] Init failed (non-critical):", err);
  });
});

app.on("window-all-closed", () => {
  // Don't quit — stay in tray (having a listener prevents the default quit)
});

app.on("before-quit", () => {
  isQuitting = true;
  globalShortcut.unregisterAll();
  ollamaManager?.stop();
});

// ─── Window ──────────────────────────────────────────────

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1100,
    height: 720,
    minWidth: 800,
    minHeight: 500,
    frame: false,
    backgroundColor: "#0a0a0c",
    show: false,
    webPreferences: {
      preload: join(__dirname, "../preload/index.mjs"),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: false,
    },
  });

  // Load renderer
  if (process.env.ELECTRON_RENDERER_URL) {
    mainWindow.loadURL(process.env.ELECTRON_RENDERER_URL);
  } else {
    mainWindow.loadFile(join(__dirname, "../renderer/index.html"));
  }

  mainWindow.on("ready-to-show", () => {
    mainWindow?.show();
  });

  // Minimize to tray instead of closing
  mainWindow.on("close", (e) => {
    if (!isQuitting) {
      e.preventDefault();
      mainWindow?.hide();
    }
  });
}

// ─── Tray ────────────────────────────────────────────────

function createTray() {
  // Placeholder icon — replace with real icon
  const icon = nativeImage.createEmpty();
  tray = new Tray(icon);

  const contextMenu = Menu.buildFromTemplate([
    { label: "Open Volo", click: () => mainWindow?.show() },
    { type: "separator" },
    { label: "Listening: On", enabled: false },
    { type: "separator" },
    {
      label: "Quit",
      click: () => {
        (app as typeof app & { isQuitting: boolean }).isQuitting = true;
        app.quit();
      },
    },
  ]);

  tray.setToolTip("Volo");
  tray.setContextMenu(contextMenu);
  tray.on("click", () => mainWindow?.show());
}

// ─── Global Shortcuts ────────────────────────────────────

function registerShortcuts() {
  globalShortcut.register("CommandOrControl+Shift+V", () => {
    if (mainWindow?.isVisible()) {
      mainWindow.focus();
    } else {
      mainWindow?.show();
    }
    // Notify renderer to activate voice
    mainWindow?.webContents.send("activate-voice");
  });
}

// ─── IPC Handlers ────────────────────────────────────────

// Window controls (custom titlebar)
ipcMain.on("window:minimize", () => {
  console.log("[IPC] minimize");
  mainWindow?.minimize();
});
ipcMain.on("window:maximize", () => {
  console.log("[IPC] maximize");
  if (mainWindow?.isMaximized()) {
    mainWindow.unmaximize();
  } else {
    mainWindow?.maximize();
  }
});
ipcMain.on("window:close", () => {
  console.log("[IPC] close");
  mainWindow?.hide();
});

// Open external links
ipcMain.on("open-external", (_e, url: string) => {
  shell.openExternal(url);
});

// Volo API calls for the renderer. The UI is served from file://, so direct browser fetches would be
// blocked by CORS; the main process makes them instead and only for validated requests to the
// API origin baked in at build time (see electron.vite.config.ts).
// The session token lives only here (encrypted on disk with safeStorage); the renderer never sees it.
let apiSession: ReturnType<typeof createApiSession> | null = null;
function getApiSession() {
  apiSession ??= createApiSession({
    baseUrl: __VOLO_API_URL__,
    fetchFn: net.fetch.bind(net) as unknown as FetchFn,
    store: createTokenStore({
      file: join(app.getPath("userData"), "volo-session.json"),
      safeStorage,
      fs,
      newId: randomUUID,
    }),
  });
  return apiSession;
}

ipcMain.handle("api:request", async (_e, raw: unknown) => {
  try {
    return await getApiSession().request(validateApiRequest(raw));
  } catch (err) {
    return { status: 0, body: err instanceof Error ? err.message : "request failed" };
  }
});

// Ollama status
ipcMain.handle("ollama:status", async () => {
  return ollamaManager.isRunning();
});

ipcMain.handle("ollama:install", async () => {
  return ollamaManager.install();
});
