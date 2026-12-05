// One part of the bar's alert plate, with its own click
import QtQuick

Item {
    id: root

    default property alias content: row.data
    signal clicked

    implicitWidth: row.implicitWidth
    height: 36
    anchors.verticalCenter: parent ? parent.verticalCenter : undefined

    Row {
        id: row
        anchors.verticalCenter: parent.verticalCenter
        spacing: 8
    }

    MouseArea {
        anchors.fill: parent
        cursorShape: Qt.PointingHandCursor
        onClicked: root.clicked()
    }
}
