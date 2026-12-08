// Top bar: the island bar, reserving its height at the top of every screen, and over it a window of its
// own for the Spine's moving lights. Only that window redraws while lights move; the islands' glow would
// otherwise be repainted every frame, costing about half a CPU core.
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.services

Scope {
    id: root

    required property var modelData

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
        }
    }

    // clicks pass straight through to the bar
    PanelWindow {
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
            islands: islandBar.islands
            down: Sensors.rxRate
            up: Sensors.txRate
            disk: Sensors.readRate + Sensors.writeRate
        }
    }
}
