// Selectable list row with accent border when active and a hover tint
import QtQuick
import qs.theme

Rectangle {
    id: root

    property bool active: false
    readonly property alias hovered: area.containsMouse
    signal clicked

    height: 32
    color: area.containsMouse ? Qt.alpha(Theme.accent, 0.12) : active ? Qt.alpha(Theme.accent, 0.08) : "transparent"
    border.color: active ? Theme.accent : Theme.line

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: root.clicked()
    }
}
