/**
 * App configuration.
 * API_URL defaults to production. Override via environment variable for development.
 */

// In production builds, this is the deployed API URL.
// In development, electron-vite injects VITE_API_URL from .env
// `npm run dev` talks to a local API; plain production-mode builds keep the placeholder.
// Staging/release builds (npm run package:staging|release) require VITE_API_URL and fail without it.
const DEFAULT_API_URL = import.meta.env.DEV ? "http://localhost:8080" : "https://api.volo.yourdomain.com";

export const config = {
  apiUrl: import.meta.env.VITE_API_URL || DEFAULT_API_URL,
  ollamaUrl: "http://localhost:11434",
  appVersion: "0.1.0",
} as const;

export type Config = typeof config;
