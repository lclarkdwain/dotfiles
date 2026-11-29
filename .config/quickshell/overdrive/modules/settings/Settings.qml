// Settings window (Super+Grave): page list on the left, the page in a Frame on the right
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import "pages"

Scope {
    id: root

    readonly property var groups: [
        { name: "STYLE", pages: ["WALLPAPER & STYLE", "PANELS"] },
        { name: "CONNECTIONS", pages: ["NETWORK", "DEVICES", "AUDIO"] },
        { name: "SYSTEM", pages: ["UPDATES", "SERVICES", "APPS"] },
        { name: "GENERAL", pages: ["LANGUAGE & REGION", "ABOUT"] }
    ]
    readonly property var pages: groups.reduce((all, g) => all.concat(g.pages), [])

    IpcHandler {
        target: "settings"
        function toggle(): void { Panels.toggleSettings(); }
        function page(name: string): void { Panels.openSettings(root.pages.indexOf(name.toUpperCase())); }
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
            implicitWidth: 1120
            implicitHeight: 740
            minimumSize: Qt.size(900, 560)
            color: Theme.bg
            onClosed: Panels.settingsOpen = false

            // Esc closes from anywhere in the window, text fields included
            Shortcut {
                sequence: "Escape"
                onActivated: Panels.settingsOpen = false
            }

            // ---- page list
            Rectangle {
                id: nav

                width: 230
                height: parent.height
                color: Theme.mantle

                Rectangle {
                    anchors.right: parent.right
                    width: 1
                    height: parent.height
                    color: Theme.line
                }

                Column {
                    x: 16
                    y: 18
                    width: parent.width - 32
                    spacing: 4

                    Text {
                        text: "OVERDRIVE"
                        color: Theme.fg
                        font.family: Theme.ui
                        font.pixelSize: 22
                        font.bold: true
                        font.letterSpacing: 3
                    }

                    Note { text: "//  SETTINGS"; bottomPadding: 10 }

                    Repeater {
                        model: root.groups

                        Column {
                            id: group

                            required property var modelData

                            width: parent.width
                            spacing: 4

                            Heading { text: "◆  " + group.modelData.name }

                            Repeater {
                                model: group.modelData.pages

                                ListRow {
                                    id: entry

                                    required property string modelData
                                    readonly property int pageIndex: root.pages.indexOf(modelData)

                                    width: group.width
                                    height: 30
                                    active: Panels.settingsPage === pageIndex
                                    onClicked: Panels.settingsPage = pageIndex

                                    Rectangle {
                                        visible: entry.active
                                        width: 3
                                        height: parent.height
                                        color: Theme.accent
                                    }

                                    Text {
                                        x: 12
                                        anchors.verticalCenter: parent.verticalCenter
                                        text: entry.modelData
                                        color: entry.active ? Theme.bright : Theme.muted
                                        font.family: Theme.ui
                                        font.pixelSize: 12
                                        font.bold: true
                                        font.letterSpacing: 1
                                    }
                                }
                            }
                        }
                    }
                }

                Note {
                    x: 16
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: 14
                    text: "[ESC] CLOSE"
                }
            }

            // ---- the page
            Frame {
                anchors.left: nav.right
                anchors.right: parent.right
                anchors.top: parent.top
                anchors.bottom: parent.bottom
                anchors.margins: 14
                title: root.pages[Panels.settingsPage] || ""
                subtitle: (root.groups.find(g => g.pages.includes(root.pages[Panels.settingsPage])) || { name: "" }).name

                Loader {
                    anchors.fill: parent
                    sourceComponent: [style, panels, network, devices, audio, updates, services, apps, region, about][Panels.settingsPage]
                }
            }

            Component { id: style; StylePage {} }
            Component { id: panels; PanelsPage {} }
            Component { id: network; NetworkPage {} }
            Component { id: devices; DevicesPage {} }
            Component { id: audio; AudioPage {} }
            Component { id: updates; UpdatesPage {} }
            Component { id: services; ServicesPage {} }
            Component { id: apps; AppsPage {} }
            Component { id: region; RegionPage {} }
            Component { id: about; AboutPage {} }
        }
    }
}
