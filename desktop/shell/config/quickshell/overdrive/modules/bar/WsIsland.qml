// The workspaces island: the Workspaces cells without boxes inside one HUD frame. The frame's header bar
// slides over the focused workspace, two hairlines drop from it through the frame's top and bottom edges,
// and corner marks and a tint close round the cell, so the selection is part of the frame. Overflow and
// the special-workspace strip come from Workspaces.
import QtQuick
import Quickshell.Hyprland
import qs.theme

Island {
    id: root

    property var barScreen: null
    property real maxWidth: 100000

    readonly property real selX: ws.selW > 0 ? root.contentRow.x + ws.x + ws.selX : -1
    readonly property real selW: ws.selW

    pad: 4
    attention: Hyprland.workspaces.values.some(w => w.urgent)
    headX: selX
    headW: selX >= 0 ? selW : -1

    // the selection, drawn into the frame
    Item {
        parent: root
        z: 0.5
        x: root.selX
        width: root.selW
        height: root.height
        visible: root.selX >= 0

        Behavior on x { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }
        Behavior on width { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }

        Rectangle { anchors.fill: parent; anchors.topMargin: 3; anchors.bottomMargin: 3; color: Qt.alpha(Theme.accent, 0.14) }
        // hairlines through the frame's top and bottom edges
        Rectangle { x: 0; y: -4; width: 1; height: parent.height + 8; color: Qt.alpha(Theme.accent, 0.45) }
        Rectangle { x: parent.width - 1; y: -4; width: 1; height: parent.height + 8; color: Qt.alpha(Theme.accent, 0.45) }
        Rectangle { x: 0; y: parent.height - 4; width: 6; height: 2; color: Theme.accentHi }
        Rectangle { x: parent.width - 6; y: parent.height - 4; width: 6; height: 2; color: Theme.accentHi }
    }

    Workspaces {
        id: ws
        barScreen: root.barScreen
        framed: false
        slash: false
        maxWidth: root.maxWidth - 2 * root.pad
        anchors.verticalCenter: parent.verticalCenter
    }
}
