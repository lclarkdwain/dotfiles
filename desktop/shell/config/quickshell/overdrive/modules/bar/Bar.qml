// Top bar: the island bar, reserving its height at the top of every screen, and over it a window of its
// own for the Spine's moving lights. Only that window redraws while lights move; the islands' glow would
// otherwise be repainted every frame, costing about half a CPU core.
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Wayland
import qs.services

Scope {
    id: root

    required property var modelData
    readonly property bool signalLights: Config.bar.signalLights && !Toggles.gameMode

    PanelWindow {
        id: bar

        screen: root.modelData
        anchors.top: true
        anchors.left: true
        anchors.right: true
        implicitHeight: 44
        exclusiveZone: 44
        color: "transparent"
        WlrLayershell.layer: WlrLayer.Top
        WlrLayershell.namespace: "overdrive-bar"

        IslandBar {
            id: islandBar
            anchors.fill: parent
            barScreen: bar.screen
            rowDots: floatRow.active ? floatRow.dots : []
        }
    }

    FloatRow {
        id: floatRow
        screen: root.modelData
        centreX: islandBar.clockMid
        clockBottom: islandBar.clockBottom
    }

    // clicks pass straight through to the bar
    PanelWindow {
        visible: root.signalLights
        screen: root.modelData
        anchors.top: true
        anchors.left: true
        anchors.right: true
        implicitHeight: 44
        exclusionMode: ExclusionMode.Ignore
        color: "transparent"
        mask: Region {}
        WlrLayershell.layer: WlrLayer.Top
        WlrLayershell.namespace: "overdrive-bar-signal"

        Spine {
            anchors.fill: parent
            paths: false
            // nobody sees the lights under a fullscreen window or the lock
            live: root.signalLights && !Session.locked && !(Hyprland.monitorFor(root.modelData)?.activeWorkspace?.hasFullscreen ?? false)
            islands: islandBar.islands
            down: Sensors.rxRate
            up: Sensors.txRate
            disk: Sensors.readRate + Sensors.writeRate
        }
    }
}
