/**
 * Persistent device identity + encrypted session token for the main process.
 *
 * - The device id is a random id created once and stored in plain text (it is an identifier, not a
 *   secret).
 * - The token is encrypted with Electron's safeStorage (DPAPI on Windows) before it touches disk.
 *   If encryption is unavailable the token is kept in memory only: it is never written in clear.
 *
 * Electron and the filesystem are injected so this can be unit-tested.
 */
import type { TokenStore } from "./apiSession";

export interface SafeStorageLike {
  isEncryptionAvailable(): boolean;
  encryptString(plain: string): Buffer;
  decryptString(encrypted: Buffer): string;
}

export interface FsLike {
  readFileSync(path: string, encoding: "utf8"): string;
  writeFileSync(path: string, data: string, encoding: "utf8"): void;
}

interface Persisted {
  deviceId?: string;
  token?: string; // base64 of the safeStorage ciphertext
}

export function createTokenStore(opts: {
  file: string;
  safeStorage: SafeStorageLike;
  fs: FsLike;
  newId: () => string;
}): TokenStore {
  const { file, safeStorage, fs, newId } = opts;

  function load(): Persisted {
    try {
      const parsed = JSON.parse(fs.readFileSync(file, "utf8"));
      return parsed && typeof parsed === "object" ? (parsed as Persisted) : {};
    } catch {
      return {};
    }
  }
  function save(data: Persisted): void {
    try {
      fs.writeFileSync(file, JSON.stringify(data), "utf8");
    } catch {
      /* best effort: the session simply is not remembered across restarts */
    }
  }

  const state = load();
  // Token cached in memory so a missing/failed keystore does not force re-registration every call.
  let memoryToken: string | null = null;
  if (state.token) {
    try {
      if (safeStorage.isEncryptionAvailable()) memoryToken = safeStorage.decryptString(Buffer.from(state.token, "base64"));
    } catch {
      delete state.token; // unreadable (e.g. different user profile): start over
    }
  }

  return {
    getToken: () => memoryToken,
    setToken(token) {
      memoryToken = token;
      if (safeStorage.isEncryptionAvailable()) {
        state.token = safeStorage.encryptString(token).toString("base64");
        save(state);
      }
    },
    clearToken() {
      memoryToken = null;
      if (state.token) {
        delete state.token;
        save(state);
      }
    },
    getDeviceId() {
      if (!state.deviceId) {
        state.deviceId = `desktop-${newId()}`;
        save(state);
      }
      return state.deviceId;
    },
  };
}
