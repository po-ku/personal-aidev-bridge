self.addEventListener("push", (event) => {
  let title = "personal-aidev-bridge";
  let body = "Notification";
  let sessionId = "";
  let workDir = "";
  let url = "";
  try {
    const data = event.data ? event.data.json() : {};
    title = data.title || title;
    body = data.body || body;
    sessionId = data.session_id || "";
    workDir = data.work_dir || "";
    url = data.url || "";
  } catch (_) {
    // ignore malformed payloads
  }
  event.waitUntil(
    self.registration.showNotification(title, {
      body,
      data: { session_id: sessionId, work_dir: workDir, url },
    }),
  );
});

function resolveNotificationTarget(data) {
  const payload = data || {};
  if (typeof payload.url === "string" && payload.url.startsWith("/") && !payload.url.startsWith("//")) {
    return payload.url;
  }
  if (payload.work_dir) {
    const params = new URLSearchParams({ work_dir: payload.work_dir });
    if (payload.session_id) {
      params.set("session", payload.session_id);
    }
    return "/?" + params.toString();
  }
  return "/";
}

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const target = resolveNotificationTarget(event.notification.data);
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
