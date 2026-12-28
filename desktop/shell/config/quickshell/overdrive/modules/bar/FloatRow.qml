// The bar's passing islands: the alerts and the track title float under the clock, growing outward, over
// windows without taking their space. One shows for a few seconds when it starts; otherwise the row stays
// hidden behind header-bar segments on the clock until it is right-clicked, or while hovering the clock
// opens Today. Over a fullscreen window only the alerts stay.
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Wayland
import qs.components
import qs.modules.cards
import qs.services
import qs.theme

PanelWindow {
    id: root

    // the clock's centre x and bottom, in screen coordinates
    property real centreX: width / 2
    property real clockBottom: 38
    // dev: every island on with made-up values, and clicks off
    property bool mock: false

    readonly property bool fullscreen: Hyprland.monitorFor(screen)?.activeWorkspace?.hasFullscreen ?? false
    readonly property bool rec: mock || Recorder.recording
    readonly property bool mic: mock || Privacy.mic
    readonly property bool shared: mock || Privacy.screen
    // a bot waits for the user; not worth covering a fullscreen window
    readonly property int needing: mock ? 1 : fullscreen ? 0 : Agents.needing.length
    readonly property bool alerts: rec || mic || shared || needing > 0
    readonly property bool media: !fullscreen && (mock || Config.bar.media && Media.player !== null)
    readonly property bool active: !Session.locked && (alerts || media)
    // the clock's header-bar segments, one per active island in its colour
    readonly property var dots: [rec ? Theme.alert : "", mic ? Theme.warn : "", shared ? Theme.warn : "", needing ? Theme.head : "", media ? Theme.sign.audio : ""].filter(c => c !== "")
    readonly property string screenName: screen ? screen.name : ""
    readonly property bool opened: Panels.rowScreen === screenName
    property bool fresh: false
    // Today opened by hovering the clock; a click pins Today alone, as right-click is the row's own toggle
    readonly property bool todayHere: Panels.open === "dashboard" && !Panels.dashHover.pinned && (Panels.dashScreen === "" || Panels.dashScreen === screenName)
    readonly property bool shown: active && (fresh || opened || todayHere)
    // 0..1 as the row slides out from under the clock
    property real reveal: shown ? 1 : 0
    Behavior on reveal { NumberAnimation { duration: 240; easing.type: Easing.OutCubic } }
    // the row's bottom on screen as it slides, for Today to hang below it; 0 while hidden
    readonly property real bottom: reveal > 0 ? stage.y + row.y + row.height : 0

    // an island that starts shows the row for a while
    property var was: [false, false, false, 0, false]
    readonly property var now: [rec, mic, shared, needing, media]
    onNowChanged: {
        if (now.some((n, i) => n > was[i])) {
            fresh = true;
            freshTimer.restart();
        }
        was = now;
    }
    Timer { id: freshTimer; interval: 4000; onTriggered: root.fresh = false }
    onActiveChanged: if (!active && opened) Panels.rowScreen = ""

    onBottomChanged: Panels.setRowBottom(screenName, bottom)
    Component.onCompleted: Panels.setRowBottom(screenName, bottom)

    SystemClock { id: recClock; enabled: Recorder.recording; precision: SystemClock.Seconds }

    visible: reveal > 0
    anchors.top: true
    anchors.left: true
    anchors.right: true
    implicitHeight: 96
    exclusionMode: ExclusionMode.Ignore
    color: "transparent"
    mask: Region { item: row }
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "overdrive-bar-float"

    // the row sits between the clock and Today, so hovering it keeps Today open
    HoverHandler {
        onHoveredChanged: Panels.dashHover.bridgeHovered = hovered
    }
    // a window hidden under the pointer may never report the leave
    onVisibleChanged: if (!visible) Panels.dashHover.bridgeHovered = false

    // everything below the clock's bottom edge, so the row slides out from under it
    Item {
        id: stage
        y: root.fullscreen ? 0 : root.clockBottom
        width: parent.width
        height: parent.height - y
        clip: true

        // the link up to the clock; Today's tether carries the chain on below the row
        Tether {
            visible: !root.fullscreen && row.y > 0
            x: row.x
            y: row.y
            at: root.centreX - row.x
            length: row.y
            anchored: root.opened
        }

        Row {
            id: row
            x: Math.round(Math.max(8, Math.min(root.width - width - 8, root.centreX - width / 2)))
            y: -height + root.reveal * (height + (root.fullscreen ? 8 : 14))
            spacing: 18

            Behavior on x { NumberAnimation { duration: 160; easing.type: Easing.OutCubic } }
            add: Transition {
                NumberAnimation { property: "opacity"; from: 0; to: 1; duration: 180 }
                NumberAnimation { property: "y"; from: -10; to: 0; duration: 180; easing.type: Easing.OutCubic }
            }
            move: Transition {
                NumberAnimation { property: "x"; duration: 160; easing.type: Easing.OutCubic }
            }

            Island {
                visible: root.rec
                interactive: true
                sign: Theme.alert
                onClicked: if (!root.mock) Recorder.run([])
                BarAlert { text: "REC " + (root.mock ? "00:42" : Recorder.elapsed(recClock.date.getTime())); anchors.verticalCenter: parent.verticalCenter }
            }

            Island {
                visible: root.mic
                interactive: true
                sign: Theme.warn
                onClicked: if (!root.mock) Audio.toggleMicMute()
                Key { text: Audio.micMuted ? "MIC OFF" : "MIC" }
                Value { width: Math.min(implicitWidth, 140); elide: Text.ElideRight; text: root.mock ? "ZOOM" : Privacy.micApps; color: Audio.micMuted ? Theme.dim : Theme.warn }
            }

            Island {
                visible: root.shared
                sign: Theme.warn
                Key { text: "SCREEN" }
                Value { text: "SHARED"; color: Theme.warn }
            }

            Island {
                visible: root.needing > 0
                interactive: true
                sign: Theme.head
                onClicked: if (!root.mock) Agents.show(root.needing === 1 ? Agents.needing[0] : "overview")
                Key { text: "AGENTS" }
                Value { text: root.needing + (root.needing === 1 ? " NEEDS YOU" : " NEED YOU"); color: Theme.head }
            }

            Island {
                visible: root.media
                interactive: true
                sign: Theme.sign.audio
                onClicked: if (!root.mock) Panels.toggleDash()
                Key { text: root.mock || Media.playing ? "PLAY" : "PAUSE" }
                Text {
                    width: Math.min(implicitWidth, 180)
                    elide: Text.ElideRight
                    text: root.mock ? "NEON SKYLINE" : Media.plain(Media.player ? (Media.player.trackTitle || Media.player.identity || "") : "")
                    textFormat: Text.PlainText
                    color: Theme.fg
                    font.family: Theme.text
                    font.pixelSize: 12
                    anchors.verticalCenter: parent.verticalCenter
                }
            }
        }
    }
}
