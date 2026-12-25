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
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "clearNotifications"
        description: "Dismiss all notification pop-ups"
        onPressed: Notifs.clearPopups()
    }

    PanelWindow {
        id: win
        // room around the toasts for their frame lines to run past the corners
        readonly property real room: Tokens.px(16)

        visible: Notifs.popups.length > 0
        anchors.top: true
        anchors.right: true
        // the full height, so a long stack is not cut off; clicks beside it pass through
        anchors.bottom: true
        implicitWidth: Tokens.px(380) + 2 * room
        color: "transparent"
        exclusionMode: ExclusionMode.Normal
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-notifications"
        mask: Region { item: stack }

        Column {
            id: stack
            x: win.room
            y: win.room
            width: parent.width - 2 * win.room
            spacing: Tokens.s5

            Repeater {
                model: ScriptModel { values: Notifs.popups }

                Toast {
                    required property var modelData
                    notif: modelData
                }
            }
        }
    }
}
