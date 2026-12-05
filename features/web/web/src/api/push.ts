import { apiRequest } from "./client";

export type VapidConfig =
  | { enabled: false }
  | { enabled: true; public_key: string };

export type PushSubscriptionJSON = {
  endpoint: string;
  keys: {
    p256dh: string;
    auth: string;
  };
};

export async function getVapidConfig(): Promise<VapidConfig> {
  return apiRequest<VapidConfig>("/api/web/push/vapid-public-key");
}

export async function subscribePush(sub: PushSubscriptionJSON): Promise<PushSubscriptionJSON> {
  return apiRequest<PushSubscriptionJSON>("/api/web/push/subscriptions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(sub),
  });
}

export async function unsubscribePush(endpoint: string): Promise<void> {
  await apiRequest<void>("/api/web/push/subscriptions", {
    method: "DELETE",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ endpoint }),
  });
}

function urlBase64ToUint8Array(base64String: string): Uint8Array {
  const padding = "=".repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, "+").replace(/_/g, "/");
  const raw = atob(base64);
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) {
    out[i] = raw.charCodeAt(i);
  }
  return out;
}

export async function enableBrowserPush(publicKey: string): Promise<PushSubscriptionJSON> {
  if (!("serviceWorker" in navigator) || !("PushManager" in window)) {
    throw new Error("このブラウザは Push 通知に対応していません");
  }
  const permission = await Notification.requestPermission();
  if (permission !== "granted") {
    throw new Error("通知が許可されませんでした");
  }
  const registration = await navigator.serviceWorker.register("/sw.js");
  const sub = await registration.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: urlBase64ToUint8Array(publicKey) as BufferSource,
  });
  const json = sub.toJSON();
  if (!json.endpoint || !json.keys?.p256dh || !json.keys?.auth) {
    throw new Error("PushSubscription が不完全です");
  }
  const payload: PushSubscriptionJSON = {
    endpoint: json.endpoint,
    keys: { p256dh: json.keys.p256dh, auth: json.keys.auth },
  };
  await subscribePush(payload);
  return payload;
}

export async function disableBrowserPush(): Promise<void> {
  if (!("serviceWorker" in navigator)) {
    return;
  }
  const registration = await navigator.serviceWorker.getRegistration();
  const sub = await registration?.pushManager.getSubscription();
  if (!sub) {
    return;
  }
  const endpoint = sub.endpoint;
  await sub.unsubscribe();
  await unsubscribePush(endpoint);
}
