/**
 * One place for every link and release detail on the page.
 * When a new release is published, change RELEASE_TAG / VERSION here and nowhere else.
 */
export const VERSION = "0.1.0";
export const RELEASE_TAG = "staging-0.1.0";
const RELEASES = "https://github.com/OPetricevic/volo/releases";
const ASSETS = `${RELEASES}/download/${RELEASE_TAG}`;

export const LINKS = {
  windowsInstaller: `${ASSETS}/Volo-Staging-Setup-${VERSION}.exe`,
  extensionZip: `${ASSETS}/volo-extension-staging-${VERSION}.zip`,
  releases: RELEASES,
  github: "https://github.com/OPetricevic/volo",
  issues: "https://github.com/OPetricevic/volo/issues",
  privacy: "https://github.com/OPetricevic/volo/blob/main/PRIVACY.md",
  docs: "https://opetricevic.github.io/volo-docs/",
} as const;

/** `winget install ...` once Volo is in the winget catalog. Flip WINGET_AVAILABLE then. */
export const WINGET_COMMAND = "winget install Volo";
export const WINGET_AVAILABLE = false;

export type PrimaryDownload = { label: string; href: string; kind: "windows" | "browser" | "scroll" };

/** What a visitor most likely wants: the Windows installer on Windows, the extension elsewhere. */
export function primaryDownload(userAgent: string): PrimaryDownload {
  if (/Android|iPhone|iPad|iPod/i.test(userAgent)) {
    return { label: "Download", href: "#download", kind: "scroll" }; // nothing to install on a phone
  }
  if (/Windows/i.test(userAgent)) {
    return { label: "Download for Windows", href: LINKS.windowsInstaller, kind: "windows" };
  }
  return { label: "Add to Browser", href: LINKS.extensionZip, kind: "browser" };
}
