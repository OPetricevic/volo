// electron-builder configuration.
//
// VOLO_CHANNEL=staging (set by scripts/package.mjs) produces a build that:
//   - installs NEXT TO production (different appId, product name, shortcut, installer name)
//   - has no publish target, so it never checks production releases for updates
//
// Anything else is the production configuration.
const staging = process.env.VOLO_CHANNEL === "staging";

const config = {
  appId: staging ? "com.volo.desktop.staging" : "com.volo.desktop",
  productName: staging ? "Volo Staging" : "Volo",
  directories: { output: "release" },
  files: [
    "out/**/*",
    "package.json",
    // Dictation (local Whisper through onnxruntime-node) ships for Windows x64 only: drop the other
    // platforms' binaries and the browser/WASM runtime, which together would add about 300 MB.
    "!node_modules/onnxruntime-node/bin/napi-v6/{darwin,linux}/**",
    "!node_modules/onnxruntime-node/bin/napi-v6/win32/arm64/**",
    // GPU (DirectML) libraries: dictation runs on the CPU, so these are dead weight (about 38 MB).
    "!node_modules/onnxruntime-node/bin/napi-v6/win32/x64/{DirectML,dxcompiler,dxil}.dll",
    "!node_modules/onnxruntime-web/**",
    "!node_modules/@img/sharp-wasm32/**",
  ],
  // Native libraries must be real files on disk (the .node addon loads onnxruntime.dll next to it).
  asarUnpack: [
    "node_modules/onnxruntime-node/bin/napi-v6/win32/x64/**",
    "node_modules/@img/sharp-win32-x64/**",
  ],
  win: {
    target: staging ? ["nsis"] : ["nsis", "portable"],
    icon: "assets/icon.ico",
  },
  nsis: {
    oneClick: false,
    allowToChangeInstallationDirectory: true,
    // Each target needs its own file name: sharing one made the portable exe overwrite the
    // installer, and latest.yml (the auto-update feed) points at the NSIS installer.
    artifactName: staging ? "Volo-Staging-Setup-${version}.${ext}" : "Volo-Setup-${version}.${ext}",
    include: "installer/nsis-options.nsh",
    perMachine: false,
    createDesktopShortcut: true,
    createStartMenuShortcut: true,
    shortcutName: staging ? "Volo Staging" : "Volo",
    deleteAppDataOnUninstall: false,
  },
};

config.portable = { artifactName: "Volo-Portable-${version}.${ext}" };

// Without an explicit value electron-builder auto-detects the GitHub repo and would still
// generate an update feed for staging builds, so staging opts out explicitly.
config.publish = staging
  ? null
  : { provider: "github", owner: "OPetricevic", repo: "volo", releaseType: "release" };

module.exports = config;
