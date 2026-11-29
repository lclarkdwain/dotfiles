// Notification pop-up stack, top right; the server and history live in services/Notifs
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import Quickshell.Wayland
import qs.services
import qs.theme

Scope {
    IpcHandler {
        target: "notifications"
        function clear(): void { Notifs.clearPopups(); }
        function toggle(): void { Panels.toggle("sidebar"); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "clearNotifications"
        description: "Dismiss all notification pop-ups"
        onPressed: Notifs.clearPopups()
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "notifications"
        description: "Toggle the sidebar: quick toggles, recordings and notifications"
        onPressed: Panels.toggle("sidebar")
    }

    PanelWindow {
        visible: Notifs.tracked.values.length > 0
        anchors.top: true
        anchors.right: true
        margins.top: 8
        margins.right: 12
        implicitWidth: 400
        implicitHeight: 600
        color: "transparent"
        exclusionMode: ExclusionMode.Normal
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-notifications"
        mask: Region { item: stack }

        Column {
            id: stack
            width: parent.width
            spacing: 10

            Repeater {
                model: Notifs.tracked

                Toast {
                    required property var modelData
                    notif: modelData
                }
            }
        }
    }
}
