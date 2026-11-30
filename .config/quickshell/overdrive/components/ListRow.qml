// Selectable list row on a notched plate: cyan outline when active, brighter edge on hover
import QtQuick
import qs.theme

Item {
    id: root

    property bool active: false
    readonly property alias hovered: area.containsMouse
    signal clicked

    height: 32

    Chamfer {
        anchors.fill: parent
        z: -1
        topRight: 6
        notch: 4
        fill: root.active ? Theme.surface : "transparent"
        stroke: root.active ? Theme.accent : area.containsMouse ? Theme.dim : Theme.line
    }

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: root.clicked()
    }
}
