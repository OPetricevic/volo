# Volo Privacy Policy

_Last updated: 2026-11-28 · Applies to the Volo browser extension, the Volo desktop app and the Volo API._

Volo is a voice-first browser assistant. This page explains exactly what data it handles.
Questions or deletion requests: open an issue at https://github.com/OPetricevic/volo/issues.

## What stays on your device

- **Settings and the offline retry queue** are stored in your browser's extension storage.
- **Desktop AI chat** runs on a local [Ollama](https://ollama.com) model on your PC. Your chat
  messages are not sent to Volo's servers.

## Voice recognition (important)

Volo listens for "Hey Volo" and your commands using your browser's built-in speech recognition
(the Web Speech API). **In Chrome, Edge and Opera this sends your microphone audio to the browser
vendor's speech service** (for Chrome, Google) to turn it into text. Volo does not receive or store
the audio. How that provider handles it is governed by its own privacy policy. The microphone is
only used while Volo is listening, and you can turn voice off at any time ("Off" / "Click to Talk"
modes in the popup and desktop Settings).

**Desktop dictation (the microphone button in the history chat) is different: it never sends audio
anywhere.** The desktop app transcribes it on your PC with the open-source Whisper "tiny.en" model.
The first time you use it, the app downloads that model (about 42 MB) once from Hugging Face
(`huggingface.co`) and keeps it in the app's data folder; that download is the only network request
involved, and it contains no audio and no information about you beyond what any web request reveals
(your IP address). The microphone is used only while you are recording, and Windows asks for or lets
you block microphone access in its own privacy settings.

## What Volo's servers store

Only if you use the API (sign in or sync):

| Data | Why | Notes |
|---|---|---|
| Email, display name | Account and sign-in | Google sign-in also stores your Google profile id and avatar URL |
| Password | Sign-in | Stored only as a salted hash (never the password itself) |
| Voice command text (transcript), the action it was parsed to, confidence, timestamp | Your command history, suggestions, pattern learning | Text only, no audio |
| Macros and settings | Sync across your devices | |
| Device id/name/platform, session token hash | Keep you signed in per device | Tokens are stored hashed |

Volo does **not** read your browsing history, page contents or passwords, and the extension does not send the address of the page you are on. It does not sell data and
contains no advertising or third-party analytics.

## Third-party services

- **Browser speech service** — see above (browser extension only).
- **Hugging Face** — hosts the Whisper model the desktop app downloads once for dictation (no audio is sent).
- **Resend** — sends account emails (password reset, email verification) to your address.
- **Sentry** — receives error reports from the API server for debugging, if enabled by the operator.
- **Google** — only if you choose "Sign in with Google".

## Your choices

- **Delete your account** — available through the API (`DELETE /api/v1/auth/account`, see
  `volo-api/docs/AUTH.md`). Your account is deactivated immediately and you are signed out of every
  device within a minute. After a **30-day grace period** (configurable by the operator) the account and everything
  attached to it (credentials, devices, sessions, command history, macros, tokens) is permanently
  erased by a daily job. Security audit-log entries are kept but de-identified (no user id, IP
  address, user agent or metadata). Need it erased sooner? Open an issue.
- **Clear your command history** — available via the API (`DELETE /api/v1/history`).
- **Use Volo without an account** — core voice commands work without signing in; nothing is synced.
- **Uninstall** — removes everything stored locally.

## Children

Volo is not directed at children under 13.

## Changes

Material changes will be noted here with a new "Last updated" date.
