# Chrome Web Store listing — Volo

Copy-paste material for the Developer Dashboard. Privacy policy URL: link to `PRIVACY.md`
in the repo (or host it on the landing page) — **required**, because the extension handles user data.

Build the upload zip with `npm run package` → `release/volo-extension-<version>.zip`.

## Name
Volo — Voice-first browser assistant

## Summary (≤132 chars)
Say "Hey Volo" to search, open sites and control your browser with your voice.

## Description
Volo lets you drive your browser by voice. Say "Hey Volo, search React hooks", "open YouTube play
lofi" or "close tab" and it happens instantly.

• Wake word and push-to-talk (Ctrl+Shift+V)
• Search, navigate, open-and-search, open-and-play, tab/browser control
• Macros: one phrase opens several sites ("Hey Volo, morning routine")
• Optional account to sync history, settings and macros across devices
• Free and open source

Voice recognition uses your browser's built-in speech service; Volo stores only the resulting text.
See the privacy policy for details.

## Category
Productivity

## Single purpose
Control the browser (search, navigate, manage tabs) with voice commands.

## Permission justifications

| Permission | Justification |
|---|---|
| `activeTab` | Act on the tab the user is currently using when a voice command runs (e.g. navigate, reload, scroll). |
| `tabs` | Open, switch and close tabs and read tab URLs/titles so commands like "close tab" or "go to GitHub" work. |
| `scripting` | Inject the on-page listening indicator and run page actions (scroll, back, find) requested by voice. |
| `storage` | Save user settings, mic preference and the offline retry queue. |
| Content script on `<all_urls>` | Show the listening indicator and listen for the wake word on whatever page the user is on. It does not read or transmit page content. |
| Microphone (runtime prompt) | Required to hear voice commands. Audio is processed by the browser's speech service; Volo never records or stores audio. |

## Data usage disclosures (dashboard checkboxes)
- Collects: **Authentication information** (email, only if the user signs in), **User activity** (voice-command text for history).
- Does NOT collect: personal communications, location, health, financial, web history, website content.
- Certifications: data is not sold; not used for unrelated purposes; not used for creditworthiness/lending.

## Assets to prepare (manual)
- Store icon 128×128: `public/icons/icon-128.png` (done)
- At least 1 screenshot 1280×800 (or 640×400): popup + a page showing the listening indicator
- Small promo tile 440×280 (optional but recommended)
