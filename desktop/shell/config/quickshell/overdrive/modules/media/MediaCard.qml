// Now-playing card on the desktop, bottom left, in a Draft frame; only while the workspace is empty. Click it for
// Today; title and artist are hidden while redacting.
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
    readonly property bool shown: Config.desktop.mediaCard && Media.player !== null && desktopEmpty && !Session.locked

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
    // stays up while the frame switches off
    visible: shown || frame.present
    anchors.bottom: true
    anchors.left: true
    margins.left: 28 - room
    margins.bottom: 28 - room
    implicitWidth: 420 + 2 * room
    implicitHeight: frame.height + 2 * room
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.layer: WlrLayer.Bottom
    WlrLayershell.namespace: "overdrive-desktop-media"

    // room around the frame for its corner marks
    readonly property int room: 12

    Draft {
        id: frame

        x: root.room
        y: root.room
        width: 420
        height: head + pad * 0.6 + col.implicitHeight + pad
        shown: root.shown
        tvOff: true
        title: "MEDIA"
        note: Media.player ? (Media.player.identity || "PLAYER").toUpperCase() : ""
        tag: Media.playing ? "PLAYING" : "PAUSED"
        sign: Theme.sign.audio

        MouseArea {
            anchors.fill: parent
            cursorShape: Qt.PointingHandCursor
            onClicked: Panels.toggleDash()
        }

        Column {
            id: col
            width: parent.width
            spacing: Tokens.s4

            Row {
                spacing: Tokens.s5

                Cover {
                    width: Tokens.px(64)
                    height: Tokens.px(64)
                }

                Column {
                    width: col.width - Tokens.px(64) - Tokens.s5
                    spacing: Tokens.s1

                    Txt {
                        width: parent.width
                        elide: Text.ElideRight
                        role: "value"
                        font.pixelSize: Tokens.px(16)
                        text: Redact.mask(Media.plain(Media.player ? (Media.player.trackTitle || "UNKNOWN TRACK") : ""))
                        color: Theme.bright
                    }
                    Txt {
                        width: parent.width
                        elide: Text.ElideRight
                        role: "caption"
                        text: Redact.mask(Media.plain(Media.player ? (Media.player.trackArtist || "") : "").toUpperCase())
                        color: Qt.alpha(Theme.sign.audio, 0.8)
                    }

                    Item { width: 1; height: Tokens.s2 }

                    // elapsed, the track as segments, length
                    Item {
                        width: parent.width
                        height: Tokens.px(14)

                        Txt { id: elapsed; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: Media.fmt(Media.player ? Media.player.position : 0); color: Theme.bright }
                        Meter {
                            x: elapsed.width + Tokens.s3
                            width: parent.width - x - length.width - Tokens.s3
                            anchors.verticalCenter: parent.verticalCenter
                            count: 32
                            stretch: true
                            thickness: Tokens.px(4)
                            value: Media.player && Media.player.length > 0 ? Media.player.position / Media.player.length * 100 : 0
                            color: Theme.sign.audio
                            off: Qt.alpha(Theme.sign.audio, 0.15)
                        }
                        Txt { id: length; anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: Media.fmt(Media.player ? Media.player.length : 0); color: Theme.muted }
                    }
                }
            }

            Item {
                width: parent.width
                height: Tokens.px(26)

                Visualiser {
                    width: parent.width - controls.width - Tokens.s5
                    height: parent.height
                }
                MediaControls {
                    id: controls
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: Tokens.s2
                    buttonWidth: 28
                    buttonHeight: 22
                    glyphSize: 12
                }
            }
        }
    }
}
