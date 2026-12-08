// Top bar: the island bar, reserving its height at the top of every screen. The space between islands
// is clear, so the wallpaper shows through.
import QtQuick
import Quickshell
import Quickshell.Wayland

PanelWindow {
    id: bar

    required property var modelData

    screen: modelData
    anchors.top: true
    anchors.left: true
    anchors.right: true
    implicitHeight: 44
    exclusiveZone: 44
    color: "transparent"
    WlrLayershell.layer: WlrLayer.Top
    WlrLayershell.namespace: "overdrive-bar"

    IslandBar {
        anchors.fill: parent
        barScreen: bar.screen
    }
}
