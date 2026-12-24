// Overdrive window: the system itself (modules, updates, services, SSH), shaped like Settings
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    IpcHandler {
        target: "system"
        function toggle(): void { Panels.toggleSystem(); }
        function page(name: string): void { Panels.openSystem(SettingsPages.systemPages.findIndex(p => p.name === name.toUpperCase())); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "system"
        description: "Toggle the Overdrive window"
        onPressed: Panels.toggleSystem()
    }

    LazyLoader {
        active: Panels.systemOpen

        FloatingWindow {
            title: "Overdrive System"
            visible: true
            implicitWidth: 1240
            implicitHeight: 800
            minimumSize: Qt.size(900, 560)
            color: Theme.bg
            onClosed: Panels.systemOpen = false

            Shortcut {
                sequence: "Escape"
                onActivated: body.back()
            }

            Glitch {
                id: tear
                anchors.fill: parent
                Component.onCompleted: Qt.callLater(() => tear.shown = true)

                SettingsBody {
                    id: body
                    anchors.fill: parent
                    shown: tear.shown
                    groups: SettingsPages.systemGroups
                    current: Panels.systemPage
                    heading: "// SYSTEM"
                    tag: "SYS-03"
                    searchable: Commands.system
                    onPicked: i => Panels.systemPage = i
                    onCloseRequested: Panels.systemOpen = false
                }
            }
        }
    }
}
