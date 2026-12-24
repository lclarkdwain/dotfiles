// Settings window (Super+Grave): page list on the left, the page in a Frame on the right
import QtQuick
import QtQuick.Shapes
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    readonly property var groups: SettingsPages.groups
    readonly property var pages: SettingsPages.pages

    IpcHandler {
        target: "settings"
        function toggle(): void { Panels.toggleSettings(); }
        function page(name: string): void { Panels.openSettings(root.pages.findIndex(p => p.name === name.toUpperCase())); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "settings"
        description: "Toggle the settings window"
        onPressed: Panels.toggleSettings()
    }

    LazyLoader {
        active: Panels.settingsOpen

        FloatingWindow {
            id: win

            title: "Overdrive Settings"
            visible: true
            implicitWidth: 1240
            implicitHeight: 800
            minimumSize: Qt.size(900, 560)
            color: Theme.bg
            onClosed: Panels.settingsOpen = false

            // Esc works from anywhere in the window, text fields included
            Shortcut {
                sequence: "Escape"
                onActivated: body.back()
            }

            // tears the window's content in once it has opened
            Glitch {
                id: tear
                anchors.fill: parent
                Component.onCompleted: Qt.callLater(() => tear.shown = true)

                SettingsBody {
                    id: body
                    anchors.fill: parent
                    shown: tear.shown
                    onPicked: i => Panels.settingsPage = i
                    onCloseRequested: Panels.settingsOpen = false
                }
            }
        }
    }
}
