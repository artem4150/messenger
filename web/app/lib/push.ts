import { apiRequest } from "./auth";

export async function registerServiceWorker(): Promise<ServiceWorkerRegistration | null> {
  if (typeof window === "undefined" || !("serviceWorker" in navigator)) {
    return null;
  }
  try {
    const registration = await navigator.serviceWorker.register("/sw.js");
    return registration;
  } catch {
    return null;
  }
}

export async function getPublicKey(): Promise<string | null> {
  if (process.env.NEXT_PUBLIC_VAPID_PUBLIC_KEY) {
    return process.env.NEXT_PUBLIC_VAPID_PUBLIC_KEY;
  }
  const resp = await apiRequest("/api/push/public-key");
  if (!resp.ok) {
    return null;
  }
  const data = (await resp.json()) as { publicKey: string };
  return data.publicKey || null;
}

export async function subscribeToPush(): Promise<boolean> {
  if (typeof window === "undefined" || !("Notification" in window)) {
    return false;
  }
  const permission = await Notification.requestPermission();
  if (permission !== "granted") {
    return false;
  }
  const registration = await registerServiceWorker();
  if (!registration || !registration.pushManager) {
    return false;
  }
  const publicKey = await getPublicKey();
  if (!publicKey) {
    return false;
  }
  const existing = await registration.pushManager.getSubscription();
  const subscription =
    existing ||
    (await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(publicKey),
    }));
  const resp = await apiRequest("/api/push/subscribe", {
    method: "POST",
    body: JSON.stringify(subscription),
  });
  return resp.ok;
}

export async function unsubscribeFromPush(): Promise<boolean> {
  const registration = await registerServiceWorker();
  if (!registration || !registration.pushManager) {
    return false;
  }
  const subscription = await registration.pushManager.getSubscription();
  if (!subscription) {
    return true;
  }
  const resp = await apiRequest("/api/push/unsubscribe", {
    method: "POST",
    body: JSON.stringify(subscription),
  });
  await subscription.unsubscribe();
  return resp.ok;
}

function urlBase64ToUint8Array(base64String: string): Uint8Array {
  const padding = "=".repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, "+").replace(/_/g, "/");
  const rawData = atob(base64);
  const outputArray = new Uint8Array(rawData.length);
  for (let i = 0; i < rawData.length; i += 1) {
    outputArray[i] = rawData.charCodeAt(i);
  }
  return outputArray;
}
