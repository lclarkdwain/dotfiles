// Selectable list row with no decoration of its own; callers mark the active row through its text
import QtQuick

Item {
    id: root

    property bool active: false
    readonly property alias hovered: area.containsMouse
    signal clicked

    height: 32

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: root.clicked()
    }
}
