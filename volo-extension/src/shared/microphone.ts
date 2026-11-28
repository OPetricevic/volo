export type MicrophonePermissionState = "granted" | "denied" | "prompt" | "unsupported";

function hasPermissionsApi(): boolean {
  return typeof navigator !== "undefined" && !!navigator.permissions?.query;
}

function hasMediaDevices(): boolean {
  return typeof navigator !== "undefined" && !!navigator.mediaDevices?.getUserMedia;
}

export async function getMicrophonePermissionState(): Promise<MicrophonePermissionState> {
  if (!hasPermissionsApi()) {
    return hasMediaDevices() ? "prompt" : "unsupported";
  }

  try {
    const result = await navigator.permissions.query({
      name: "microphone" as PermissionName,
    });

    if (result.state === "granted" || result.state === "denied" || result.state === "prompt") {
      return result.state;
    }

    return "prompt";
  } catch {
    return hasMediaDevices() ? "prompt" : "unsupported";
  }
}

export async function requestMicrophonePermission(): Promise<boolean> {
  if (!hasMediaDevices()) return false;

  try {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    for (const track of stream.getTracks()) {
      track.stop();
    }
    return true;
  } catch {
    return false;
  }
}
