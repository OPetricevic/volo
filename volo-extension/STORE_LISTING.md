# Chrome Web Store listing — Volo

Copy-paste material for the [Developer Dashboard](https://chrome.google.com/webstore/devconsole).
Everything below was checked against the code (see "Verified against the code" at the end), because
reviewers reject listings whose claims don't match the extension.

**Do not submit the staging build.** The store build must use the production API URL:
`VITE_API_URL=https://<production api> npm run package` → `release/volo-extension-<version>.zip`
(no manifest `key`; the store assigns the permanent ID). Production API and `CORS_ALLOWED_ORIGINS`
need that ID added after the first upload (see `DEPLOYMENT_PLAN.md`).

## Store listing tab

**Name:** Volo — Voice-first browser assistant

**Summary (≤132 chars):**
Say "Hey Volo" to search, open sites and control your browser with your voice.

**Category:** Productivity · **Language:** English

**Description:**

```
Volo lets you drive your browser by voice. Say "Hey Volo, search React hooks", "open YouTube play
lofi" or "close tab" and it happens.

• Wake word ("Hey Volo") or push-to-talk (Ctrl+Shift+V, Command+Shift+V on Mac)
• Search, navigate, open-and-search, open-and-play, and tab/browser control
• Macros: one phrase opens several sites ("Hey Volo, morning routine")
• Works without an account. Free and open source.

HOW YOUR VOICE IS HANDLED
Volo uses your browser's built-in speech recognition. In Chrome this sends your microphone audio to
Google's speech service to turn it into text while Volo is listening. Volo never receives, records
or stores audio. Volo's servers receive only the recognised command text, to keep your command
history and suggestions. Volo does not read your browsing history, page contents or passwords, and
does not send the address of the page you are on. You can turn listening off at any time
("Off" / "Click to Talk" modes in the popup).

Privacy policy: https://github.com/OPetricevic/volo/blob/main/PRIVACY.md
Source code: https://github.com/OPetricevic/volo
```

**Assets**
| Asset | Spec | Status |
|---|---|---|
| Store icon | 128×128 PNG | done (`public/icons/icon-128.png`) |
| Screenshots | 1280×800 (or 640×400), 1–5, JPEG/24-bit PNG, no alpha | **to make** |
| Small promo tile | 440×280 | optional, recommended |
| Marquee | 1400×560 | optional |

Screenshot ideas (capture from the production build in a normal window): 1) the popup in listening
state, 2) a search result page after "Hey Volo, search …", 3) History tab, 4) a macro run. Don't show
real personal data, and keep any caption text accurate (no "AI-powered" claims the product doesn't back).

**Homepage URL:** the landing page. **Support URL:** https://github.com/OPetricevic/volo/issues

## Privacy practices tab

**Single purpose:** Control the browser (search, navigate, manage tabs) with voice commands.

**Permission justifications**

| Permission | Justification |
|---|---|
| `storage` | Save user settings (e.g. microphone mode), an anonymous device id/token, cached macros, and a retry queue for commands made while offline. |
| Content script on all sites (`<all_urls>`) | Listen for the wake word and show the listening indicator on whatever page the user has open. It does not read or transmit page content. |
| `web_accessible_resources` (`chunks/*`) | The content script loads its own bundled code chunks. Contains no user data. |
| Microphone (runtime prompt) | Needed to hear voice commands. |

Not requested (removed as unused): `tabs`, `activeTab`, `scripting`. Tab actions (open, switch, close,
back) use APIs that need no permission.

**Remote code:** No. All code is in the package.

**Data usage** (check what Volo's servers actually receive):
- **User activity / website content: voice-command text** is sent to Volo's API to store history, suggestions and macros. (Audio is not sent to Volo.)
- **An anonymous device identifier and session token** are created on first use so history can be stored per device. No email or account is collected by the extension (it has no sign-in).
- Not collected: personal communications, location, health, financial, authentication credentials, browsing history, page contents, the current page's URL.
- Certify: not sold or transferred to third parties outside approved use cases; not used for purposes unrelated to the single purpose; not used for creditworthiness or lending.

**Note on speech:** audio goes to the browser vendor's service, not to Volo. The description says so
explicitly; keep that wording.

## Test instructions for reviewers
```
No account needed. After install, click the toolbar icon and allow the microphone. Say "Hey Volo,
search react hooks" (or press Ctrl+Shift+V first). A Google search should open. Open the popup's
History tab to see the command. The Volo API is at <production api url>.
```

## Submission checklist
- [ ] Developer account registered ($5 one-time fee, 2-step verification on) — yours to do
- [ ] Production API live and `/health` green; `CORS_ALLOWED_ORIGINS` will need the store extension ID
- [ ] `VITE_API_URL=<production api> npm run package` (the script refuses localhost and a manifest `key`)
- [ ] Upload zip, fill the tabs above, add screenshots
- [ ] Visibility: start **Unlisted** or **Private/trusted testers**, then public after it works
- [ ] After the first upload, copy the store extension ID into the production `CORS_ALLOWED_ORIGINS` and redeploy
- [ ] Review typically takes days; broad host access (`<all_urls>` content script) can trigger a longer review

## Verified against the code (2026-11-29)
- Speech: `src/content/content.ts` uses `window.SpeechRecognition || webkitSpeechRecognition` (audio goes to the browser vendor). No audio is recorded or uploaded by Volo.
- Network: only `src/shared/api.ts` calls the network, to `VITE_API_URL`. `sendCommand` sends the transcript and a timestamp; the page URL is no longer sent.
- Storage: `chrome.storage.local` only (device id, token, macro cache, retry queue, mic mode).
- Permissions: no `chrome.scripting`, no `tab.url`/`tab.title` reads, so `scripting`, `tabs` and `activeTab` were dropped.
- The popup's "Sign in to sync across devices" button pointed at a placeholder domain with no matching API route and was removed; account sign-in is not implemented in the extension yet.
