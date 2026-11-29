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

    // thin scroll indicator on the right
    Rectangle {
        visible: root.contentHeight > root.height
        x: root.width - 4
        y: root.visibleArea.yPosition * root.height
        width: 3
        height: root.visibleArea.heightRatio * root.height
        color: Theme.dim
    }
}
