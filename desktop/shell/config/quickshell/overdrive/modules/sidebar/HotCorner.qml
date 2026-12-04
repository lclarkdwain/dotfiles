// Invisible square in the screen's bottom-right corner; hovering it opens the sidebar
import QtQuick
import Quickshell
import Quickshell.Wayland
import qs.services

PanelWindow {
    required property var modelData

    screen: modelData
    visible: Config.sidebar.hover
    anchors.bottom: true
    anchors.right: true
    implicitWidth: 6
    implicitHeight: 6
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    // Top layer: fullscreen windows cover it, so games can't trip it
    WlrLayershell.layer: WlrLayer.Top
    WlrLayershell.namespace: "overdrive-desktop-hotcorner"

    Item {
        anchors.fill: parent

        HoverHandler {
            onHoveredChanged: Panels.sidebarHover.hoverTrigger(hovered)
        }
    }
}
