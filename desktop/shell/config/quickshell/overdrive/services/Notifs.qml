pragma Singleton
// Notification server and the inbox: the last 50 notifications. One whose pop-up is over stays tracked while a
// click on it can still open something, since an app stops listening once its notification is closed.
import QtQuick
import QtQml.Models
import Quickshell
import Quickshell.Hyprland
import Quickshell.Services.Notifications
import Quickshell.Wayland

Singleton {
    id: root

    readonly property alias history: history
    // ids of tracked notifications whose pop-up is over
    property var folded: []
    readonly property var popups: server.trackedNotifications.values.filter(n => !folded.includes(n.id))
    property int unread: 0

    function clearPopups() {
        for (const n of popups.slice())
            fold(n);
    }

    function live(uid: int): var {
        return server.trackedNotifications.values.find(n => n.id === uid) ?? null;
    }
    function defaultAction(n: var): var {
        return n?.actions.find(a => a.identifier === "default") ?? null;
    }

    // the pop-up is over: keep the notification if a click can still open something
    function fold(n: var): void {
        if (defaultAction(n) && !n.transient)
            folded = folded.concat([n.id]);
        else
            n.dismiss();
    }

    function rowOf(uid: int): int {
        for (let i = 0; i < history.count; i++)
            if (history.get(i).uid === uid)
                return i;
        return -1;
    }
    function count(): void {
        let n = 0;
        for (let i = 0; i < history.count; i++)
            n += history.get(i).fresh ? 1 : 0;
        unread = n;
    }
    function read(uid: int): void {
        const i = rowOf(uid);
        if (i >= 0)
            history.setProperty(i, "fresh", false);
        count();
    }
    function readAll(): void {
        for (let i = 0; i < history.count; i++)
            history.setProperty(i, "fresh", false);
        unread = 0;
    }

    function remove(uid: int): void {
        const i = rowOf(uid);
        if (i >= 0)
            history.remove(i);
        if (folded.includes(uid))
            live(uid)?.dismiss();
        count();
    }

    function record(n: var): void {
        const i = rowOf(n.id);
        if (i >= 0)
            history.remove(i);
        history.insert(0, {
            uid: n.id,
            fresh: true,
            app: (n.appName || "SYSTEM").toUpperCase(),
            entry: n.desktopEntry,
            summary: n.summary,
            body: n.body,
            time: Qt.formatDateTime(new Date(), Config.timeFormat),
            level: root.level(n)
        });
        if (history.count > 50)
            remove(history.get(50).uid);
        count();
    }

    // the sender's window, by its desktop entry or name
    function windowOf(entry: string, app: string): var {
        const names = [entry, app].filter(s => s).map(s => s.toLowerCase().replace(/\.desktop$/, ""));
        return ToplevelManager.toplevels.values.find(t => {
            const e = DesktopEntries.heuristicLookup(t.appId);
            return [t.appId, e?.id, e?.name].some(s => s && names.includes(s.toLowerCase()));
        }) ?? null;
    }

    function canOpen(uid: int, entry: string, app: string): bool {
        return defaultAction(live(uid)) !== null || windowOf(entry, app) !== null;
    }

    // let the app open what the notification is about, then go to the window it asks for, or else to its first one
    function open(uid: int): void {
        const i = rowOf(uid);
        if (i < 0)
            return;
        const row = history.get(i);
        go.asked = "";
        go.entry = row.entry;
        go.app = row.app;
        read(uid);
        defaultAction(live(uid))?.invoke();
        go.restart();
    }
    Timer {
        id: go
        property string asked: ""
        property string entry: ""
        property string app: ""
        interval: 400
        onTriggered: {
            const w = root.windowOf(entry, app);
            if (asked !== "")
                Hyprland.dispatch(`hl.dsp.focus({ window = "address:0x${asked}" })`);
            else if (w)
                Hypr.focusWindow(w);
        }
    }
    Connections {
        target: Hyprland
        enabled: go.running
        function onRawEvent(event) {
            if (event.name === "urgent")
                go.asked = event.data.replace(/^0x/, "");
        }
    }

    Instantiator {
        model: server.trackedNotifications
        delegate: Connections {
            id: watch
            required property var modelData
            target: modelData

            // the same notification sent again with new text comes without onNotification: show it once more
            function again(): void {
                if (!watch?.modelData)
                    return;
                root.record(modelData);
                if (!Toggles.dnd || modelData.urgency === NotificationUrgency.Critical)
                    root.folded = root.folded.filter(id => id !== modelData.id);
            }
            function onSummaryChanged() { Qt.callLater(again); }
            function onBodyChanged() { Qt.callLater(again); }
            function onClosed(reason) {
                const uid = modelData.id;
                root.folded = root.folded.filter(id => id !== uid);
                // the app took it back, as chat apps do once a message is read
                if (reason === NotificationCloseReason.CloseRequested)
                    root.read(uid);
            }
        }
    }

    // "critical", "warning" (x-overdrive-level hint) or ""
    function level(n) {
        if (n.urgency === NotificationUrgency.Critical)
            return "critical";
        return n.hints["x-overdrive-level"] === "warning" ? "warning" : "";
    }

    function clearHistory() {
        for (const uid of folded.slice())
            live(uid)?.dismiss();
        history.clear();
        unread = 0;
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
            root.record(n);
            // do-not-disturb: inbox only, except critical ones
            const quiet = Toggles.dnd && !critical;
            if (quiet && !root.defaultAction(n)) {
                n.dismiss();
                return;
            }
            if (quiet)
                root.folded = root.folded.concat([n.id]);
            n.tracked = true;
        }
    }
}
