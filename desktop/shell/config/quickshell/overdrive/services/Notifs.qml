pragma Singleton
// Notification server and the last 50 notifications; pop-ups are the tracked ones
import QtQuick
import Quickshell
import Quickshell.Services.Notifications

Singleton {
    id: root

    readonly property alias tracked: server.trackedNotifications
    readonly property alias history: history

    function clearPopups() {
        for (const n of server.trackedNotifications.values.slice())
            n.dismiss();
    }

    // "critical", "warning" (x-overdrive-level hint) or ""
    function level(n) {
        if (n.urgency === NotificationUrgency.Critical)
            return "critical";
        return n.hints["x-overdrive-level"] === "warning" ? "warning" : "";
    }

    function clearHistory() {
        history.clear();
    }

    ListModel {
        id: history
    }

    NotificationServer {
        id: server

        keepOnReload: false
        actionsSupported: true
        imageSupported: true
        bodyMarkupSupported: false

        onNotification: n => {
            const critical = n.urgency === NotificationUrgency.Critical;
            history.insert(0, {
                app: (n.appName || "SYSTEM").toUpperCase(),
                summary: n.summary,
                body: n.body,
                time: Qt.formatDateTime(new Date(), Config.timeFormat),
                level: root.level(n)
            });
            if (history.count > 50)
                history.remove(50);
            // do-not-disturb: history only, except critical ones
            if (Toggles.dnd && !critical)
                n.dismiss();
            else
                n.tracked = true;
        }
    }
}
