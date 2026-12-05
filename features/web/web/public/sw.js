self.addEventListener("push", (event) => {
  let title = "personal-aidev-bridge";
  let body = "Notification";
  let sessionId = "";
  try {
    const data = event.data ? event.data.json() : {};
    title = data.title || title;
    body = data.body || body;
    sessionId = data.session_id || "";
  } catch (_) {
    // ignore malformed payloads
  }
  event.waitUntil(
    self.registration.showNotification(title, {
      body,
      data: { session_id: sessionId },
    }),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const sessionId = (event.notification.data && event.notification.data.session_id) || "";
  const target = sessionId ? `/?session=${encodeURIComponent(sessionId)}` : "/";
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if ("focus" in client) {
          client.navigate(target);
          return client.focus();
        }
      }
      if (self.clients.openWindow) {
        return self.clients.openWindow(target);
      }
      return undefined;
    }),
  );
});
