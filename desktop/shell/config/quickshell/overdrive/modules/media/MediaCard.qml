// Now-playing card on the desktop, bottom left; only while the workspace is empty
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

PanelWindow {
    id: root

    required property var modelData
    readonly property var monitor: Hyprland.monitorFor(modelData)
    readonly property bool desktopEmpty: !monitor || !monitor.activeWorkspace || monitor.activeWorkspace.toplevels.values.length === 0
    readonly property bool shown: Config.desktop.mediaCard && Media.player !== null && desktopEmpty

    // whether this card is in Media's viewer count; shown can change before onCompleted runs, so sync from both
    property bool counted: false
    function syncViewer() {
        if (shown === counted)
            return;
        Media.viewers += shown ? 1 : -1;
        counted = shown;
    }
    onShownChanged: syncViewer()
    Component.onCompleted: syncViewer()
    Component.onDestruction: if (counted) Media.viewers -= 1

    screen: modelData
    visible: shown || card.present
    anchors.bottom: true
    anchors.left: true
    margins.left: 28
    margins.bottom: 28
    implicitWidth: 400
    implicitHeight: 176
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Bottom
    WlrLayershell.namespace: "overdrive-desktop-media"

    Glitch {
        id: card

        anchors.fill: parent
        shown: root.shown

        HudFrame {
            anchors.fill: parent
            sign: Theme.sign.audio
            fill: Qt.alpha(Theme.bg, 0.88)
        }

        Row {
            x: 14
            y: 10
            spacing: 10

            Text {
                id: heading
                text: "MEDIA"
                color: Theme.head
                font.family: Theme.text
                font.pixelSize: 15
                font.bold: true
                font.letterSpacing: 2
            }

            Text {
                anchors.baseline: heading.baseline
                text: "// " + (Media.playing ? "PLAYING" : "PAUSED")
                color: Theme.sign.audio
                font.family: Theme.mono
                font.pixelSize: 11
                font.letterSpacing: 1
            }
        }

        Item {
            id: body

            anchors.fill: parent
            anchors.topMargin: 36

            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: Panels.toggleDash(1)
            }

            Cover {
                id: cover
                x: 14
                y: 0
                width: 72
                height: 72
            }

            Column {
                x: cover.x + cover.width + 12
                y: 0
                width: body.width - x - 14
                spacing: 2

                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: Media.player ? (Media.player.identity || "PLAYER").toUpperCase() : ""
                    color: Theme.muted
                    font.family: Theme.mono
                    font.pixelSize: 11
                    font.letterSpacing: 1
                }

                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    text: Media.plain(Media.player ? (Media.player.trackTitle || "UNKNOWN TRACK") : "")
                    color: Theme.bright
                    font.family: Theme.ui
                    font.pixelSize: 16
                    font.bold: true
                }

                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                    text: Media.plain(Media.player ? (Media.player.trackArtist || "") : "")
                    color: Theme.fg
                    font.family: Theme.ui
                    font.pixelSize: 13
                }

                Item { width: 1; height: 3 }

                Row {
                    spacing: 6

                    Text {
                        text: Media.fmt(Media.player ? Media.player.position : 0)
                        color: Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 10
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    Seg {
                        count: 18
                        value: Media.player && Media.player.length > 0 ? Media.player.position / Media.player.length * 100 : 0
                        on: Theme.sign.audio
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    Text {
                        text: Media.fmt(Media.player ? Media.player.length : 0)
                        color: Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 10
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }
            }

            MediaControls {
                anchors.right: parent.right
                anchors.rightMargin: 14
                anchors.top: cover.bottom
                anchors.topMargin: -24
                spacing: 6
                buttonWidth: 28
                buttonHeight: 22
                glyphSize: 12
            }

            Visualiser {
                x: 14
                width: body.width - 28
                height: 30
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 14
            }
        }
    }
}
