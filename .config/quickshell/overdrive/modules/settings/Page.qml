// Scrolling page body for the settings window; children stack in a column
import QtQuick
import qs.theme

Flickable {
    id: root

    default property alias content: column.data
    property int spacing: 10

    clip: true
    contentWidth: width
    contentHeight: column.implicitHeight + 8
    boundsBehavior: Flickable.StopAtBounds

    Column {
        id: column
        width: root.width - 12
        spacing: root.spacing
    }

    // scroll position on the right: a faint track, and a thumb that brightens while scrolling
    Rectangle {
        visible: root.contentHeight > root.height
        x: root.width - 2
        width: 1
        height: root.height
        color: Theme.line
    }

    Rectangle {
        visible: root.contentHeight > root.height
        x: root.width - 3
        y: root.visibleArea.yPosition * root.height
        width: 3
        height: root.visibleArea.heightRatio * root.height
        color: Theme.accent
        opacity: root.moving ? 0.9 : 0.35
        Behavior on opacity { NumberAnimation { duration: 250 } }
    }
}
