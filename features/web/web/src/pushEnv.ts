/** True when running as an installed PWA / home-screen app. */
export function isStandalone(): boolean {
  if (typeof window === "undefined") {
    return false;
  }
  if (window.matchMedia?.("(display-mode: standalone)")?.matches) {
    return true;
  }
  const nav = window.navigator as Navigator & { standalone?: boolean };
  return nav.standalone === true;
}

/** True when this origin has an active PushManager subscription. */
export async function hasPushSubscription(): Promise<boolean> {
  if (!("serviceWorker" in navigator)) {
    return false;
  }
  const reg = await navigator.serviceWorker.getRegistration();
  if (!reg?.pushManager) {
    return false;
  }
  return (await reg.pushManager.getSubscription()) != null;
}
