// Now-playing card on the desktop, bottom left; only while the workspace is empty
import QtQuick
import QtQuick.Shapes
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
    visible: shown || card.opacity > 0
    anchors.bottom: true
    anchors.left: true
    margins.left: 28
    margins.bottom: 28
    implicitWidth: 400
    implicitHeight: 172
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Bottom
    WlrLayershell.namespace: "overdrive-media-card"

    Item {
        id: card

        anchors.fill: parent
        opacity: root.shown ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: 220; easing.type: Easing.OutCubic } }

        Item {
            id: head

            width: parent.width
            height: 26

            Shape {
                anchors.fill: parent
                preferredRendererType: Shape.CurveRenderer

                ShapePath {
                    fillColor: Theme.plate
                    strokeColor: Theme.accent
                    strokeWidth: 1
                    startX: 0
                    startY: 0
                    PathLine { x: head.width - 14; y: 0 }
                    PathLine { x: head.width; y: 14 }
                    PathLine { x: head.width; y: head.height }
                    PathLine { x: 0; y: head.height }
                    PathLine { x: 0; y: 0 }
                }
            }

            Rectangle {
                width: 3
                height: parent.height
                color: Theme.accent
            }

            Text {
                x: 12
                anchors.verticalCenter: parent.verticalCenter
                text: "MEDIA"
                color: Theme.fg
                font.family: Theme.ui
                font.pixelSize: 13
                font.bold: true
                font.letterSpacing: 2
            }

            Rectangle {
                anchors.right: parent.right
                anchors.rightMargin: 20
                anchors.verticalCenter: parent.verticalCenter
                width: 6
                height: 6
                color: Media.playing ? Theme.accent : Theme.dim

                SequentialAnimation on opacity {
                    running: Media.playing
                    loops: Animation.Infinite
                    NumberAnimation { to: 0.25; duration: 600 }
                    NumberAnimation { to: 1; duration: 600 }
                }
            }
        }

        Rectangle {
            id: body

            anchors.top: head.bottom
            anchors.topMargin: 4
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            color: Qt.alpha(Theme.bg, 0.9)
            border.color: Theme.line

            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: Panels.toggleDash(1)
            }

            Cover {
                id: cover
                x: 10
                y: 10
                width: 76
                height: 76
            }

            Column {
                x: cover.x + cover.width + 12
                y: 8
                width: body.width - x - 10
                spacing: 2

                Text {
                    text: Media.player ? (Media.player.identity || "PLAYER").toUpperCase() + "  //  " + (Media.playing ? "PLAYING" : "PAUSED") : ""
                    color: Theme.accent
                    font.family: Theme.ui
                    font.pixelSize: 10
                    font.bold: true
                    font.letterSpacing: 2
                }

                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: Media.player ? (Media.player.trackTitle || "UNKNOWN TRACK") : ""
                    color: Theme.bright
                    font.family: Theme.text
                    font.pixelSize: 15
                    font.weight: Font.DemiBold
                }

                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: Media.player ? (Media.player.trackArtist || "") : ""
                    color: Theme.muted
                    font.family: Theme.text
                    font.pixelSize: 12
                }

                Item { width: 1; height: 4 }

                Row {
                    spacing: 6

                    Text {
                        text: Media.fmt(Media.player ? Media.player.position : 0)
                        color: Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 9
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    Seg {
                        count: 18
                        value: Media.player && Media.player.length > 0 ? Media.player.position / Media.player.length * 100 : 0
                        on: Theme.accent
                        anchors.verticalCenter: parent.verticalCenter
                    }

                    Text {
                        text: Media.fmt(Media.player ? Media.player.length : 0)
                        color: Theme.dim
                        font.family: Theme.mono
                        font.pixelSize: 9
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }
            }

            MediaControls {
                anchors.right: parent.right
                anchors.rightMargin: 10
                anchors.top: cover.bottom
                anchors.topMargin: -26
                spacing: 6
                buttonWidth: 28
                buttonHeight: 22
                glyphSize: 12
            }

            Visualiser {
                x: 10
                width: body.width - 20
                height: 34
                anchors.bottom: parent.bottom
                anchors.bottomMargin: 8
            }
        }
    }
}
