// Scrolling page body for the settings window; children stack in a column
import QtQuick
import qs.services
import qs.theme

Flickable {
    id: root

    default property alias content: column.data
    property int spacing: 10
    // the outcome of the page's last action, pinned to the bottom so it shows wherever you scrolled
    property string toast: ""
    property bool toastBad: false
    // the page is reading what it shows: a line scans along the top
    property bool loading: false

    clip: true
    contentWidth: width
    contentHeight: column.implicitHeight + 8 + (toast !== "" ? toastBar.height : 0)
    boundsBehavior: Flickable.StopAtBounds

    Column {
        id: column
        // inset so section lines that run past the edges are not clipped
        x: Tokens.s4
        width: root.width - 12 - 2 * Tokens.s4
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

    Item {
        parent: root
        z: 2
        visible: root.loading
        width: root.width - 6
        height: 2
        clip: true

        Rectangle {
            id: scanLine
            width: parent.width * 0.25
            height: parent.height
            color: Theme.accent
            NumberAnimation on x {
                running: root.loading && root.visible
                from: -scanLine.width
                to: scanLine.parent.width
                duration: 1100
                loops: Animation.Infinite
            }
        }
    }

    Rectangle {
        id: toastBar
        parent: root
        z: 2
        visible: root.toast !== ""
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.rightMargin: 6
        height: toastText.implicitHeight + 16
        color: Theme.mantle
        border.color: root.toastBad ? Theme.alert : Theme.accent

        Text {
            id: toastText
            anchors.fill: parent
            anchors.margins: 8
            wrapMode: Text.Wrap
            text: Redact.mask(root.toast)
            color: root.toastBad ? Theme.alert : Theme.accent
            font.family: Theme.mono
            font.pixelSize: 12
        }
    }
}
