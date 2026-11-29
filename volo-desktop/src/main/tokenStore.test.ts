import { describe, it, expect } from "vitest";
import { createTokenStore, type FsLike, type SafeStorageLike } from "./tokenStore";

/** In-memory fs + a reversible fake "encryption" so the tests can see what reaches disk. */
function setup(opts: { encryption?: boolean; files?: Record<string, string> } = {}) {
  const files: Record<string, string> = { ...(opts.files ?? {}) };
  const fs: FsLike = {
    readFileSync: (p) => {
      if (!(p in files)) throw new Error("ENOENT");
      return files[p];
    },
    writeFileSync: (p, d) => {
      files[p] = d;
    },
  };
  const safeStorage: SafeStorageLike = {
    isEncryptionAvailable: () => opts.encryption ?? true,
    encryptString: (s) => Buffer.from(`ENC(${s})`),
    decryptString: (b) => {
      const text = b.toString();
      if (!text.startsWith("ENC(")) throw new Error("cannot decrypt");
      return text.slice(4, -1);
    },
  };
  let n = 0;
  const make = () => createTokenStore({ file: "session.json", safeStorage, fs, newId: () => `id${++n}` });
  return { files, make };
}

describe("createTokenStore", () => {
  it("creates a stable device id and keeps it across restarts", () => {
    const t = setup();
    const a = t.make();
    expect(a.getDeviceId()).toBe("desktop-id1");
    expect(a.getDeviceId()).toBe("desktop-id1");
    expect(t.make().getDeviceId()).toBe("desktop-id1"); // "restart": a new store reading the same file
  });

  it("persists the token encrypted, never in clear", () => {
    const t = setup();
    t.make().setToken("super-secret-jwt");
    expect(t.files["session.json"]).not.toContain("super-secret-jwt");
    expect(t.make().getToken()).toBe("super-secret-jwt"); // restored after a restart
  });

  it("keeps the token in memory only when encryption is unavailable", () => {
    const t = setup({ encryption: false });
    const a = t.make();
    a.setToken("jwt");
    expect(a.getToken()).toBe("jwt");
    expect(t.files["session.json"] ?? "").not.toContain("jwt");
    expect(t.make().getToken()).toBeNull();
  });

  it("clearToken removes it from memory and from disk", () => {
    const t = setup();
    const a = t.make();
    a.setToken("jwt");
    a.clearToken();
    expect(a.getToken()).toBeNull();
    expect(t.make().getToken()).toBeNull();
  });

  it("recovers from a corrupt file and from an undecryptable token", () => {
    expect(setup({ files: { "session.json": "{not json" } }).make().getToken()).toBeNull();

    const t = setup({ files: { "session.json": JSON.stringify({ deviceId: "desktop-x", token: Buffer.from("garbage").toString("base64") }) } });
    const s = t.make();
    expect(s.getDeviceId()).toBe("desktop-x"); // identity survives
    expect(s.getToken()).toBeNull(); // bad ciphertext is discarded
  });
});
