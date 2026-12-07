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

    // each page's title and its file in pages/; order here is the nav order and the page index
    readonly property var groups: [
        { name: "STYLE", pages: [{ name: "WALLPAPER & STYLE", file: "StylePage" }, { name: "WINDOWS", file: "WindowsPage" }, { name: "PANELS", file: "PanelsPage" }] },
        { name: "CONNECTIONS", pages: [{ name: "NETWORK", file: "NetworkPage" }, { name: "DEVICES", file: "DevicesPage" }, { name: "AUDIO", file: "AudioPage" }] },
        { name: "SYSTEM", pages: [{ name: "OVERDRIVE", file: "OverdrivePage" }, { name: "UPDATES", file: "UpdatesPage" }, { name: "SSH", file: "SshPage" }, { name: "SERVICES", file: "ServicesPage" }, { name: "APPS", file: "AppsPage" }] },
        { name: "GENERAL", pages: [{ name: "ACCOUNTS", file: "AccountsPage" }, { name: "LANGUAGE & REGION", file: "RegionPage" }, { name: "ABOUT", file: "AboutPage" }] }
    ]
    readonly property var pages: groups.reduce((all, g) => all.concat(g.pages), [])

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

            // tears the window's content in once it has opened
            Glitch {
                id: tear
                anchors.fill: parent
                Component.onCompleted: Qt.callLater(() => tear.shown = true)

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
                            color: Theme.head
                            font.family: Theme.text
                            font.pixelSize: 24
                            font.bold: true
                            font.letterSpacing: 3
                        }

                        Note { text: "// SETTINGS"; color: Theme.glitch; bottomPadding: 10 }

                        Repeater {
                            model: root.groups

                            Column {
                                id: group

                                required property var modelData

                                width: parent.width
                                spacing: 4

                                Heading { text: group.modelData.name }

                                Repeater {
                                    model: group.modelData.pages

                                    ListRow {
                                        id: entry

                                        required property var modelData
                                        readonly property int pageIndex: root.pages.findIndex(p => p.name === modelData.name)

                                        width: group.width
                                        height: 30
                                        active: Panels.settingsPage === pageIndex
                                        onClicked: Panels.settingsPage = pageIndex

                                        Neon {
                                            anchors.fill: parent
                                            lit: entry.active
                                            color: Theme.accent
                                            dimmed: entry.hovered ? 1 : 0.8

                                            Text {
                                                x: 14
                                                anchors.verticalCenter: parent.verticalCenter
                                                text: entry.modelData.name
                                                color: entry.active ? Theme.bright : Theme.fg
                                                font.family: Theme.ui
                                                font.pixelSize: 15
                                                font.bold: true
                                                font.letterSpacing: 1
                                            }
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
                        color: Theme.glitch
                    }
                }

                // ---- the page
                Frame {
                    anchors.left: nav.right
                    anchors.right: parent.right
                    anchors.top: parent.top
                    anchors.bottom: parent.bottom
                    anchors.margins: 14
                    title: root.pages[Panels.settingsPage]?.name ?? ""
                    // the page's group, unless the title already says it
                    subtitle: {
                        const g = (root.groups.find(g => g.pages.some(p => p.name === title)) || { name: "" }).name;
                        return title.includes(g) ? "" : g;
                    }

                    cornerCut: 40
                    cornerOutset: 14

                    // the window has no title bar, so this is the mouse's way out; it sits outside the cut
                    corner: Neon {
                        anchors.fill: parent
                        lit: closeArea.containsMouse
                        color: Theme.glitch
                        dimmed: 0.8

                        Shape {
                            anchors.fill: parent
                            preferredRendererType: Shape.CurveRenderer

                            ShapePath {
                                fillColor: "transparent"
                                strokeColor: closeArea.containsMouse ? Theme.glitch : Theme.fg
                                strokeWidth: 3
                                capStyle: ShapePath.FlatCap
                                PathMultiline {
                                    paths: [
                                        [Qt.point(2, 2), Qt.point(14, 14)],
                                        [Qt.point(14, 2), Qt.point(2, 14)]
                                    ]
                                }
                            }
                        }

                        MouseArea {
                            id: closeArea
                            anchors.fill: parent
                            anchors.margins: -3
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: Panels.settingsOpen = false
                        }
                    }

                    Loader {
                        anchors.fill: parent
                        source: root.pages[Panels.settingsPage] ? "pages/" + root.pages[Panels.settingsPage].file + ".qml" : ""
                    }
                }
            }
        }
    }
}
