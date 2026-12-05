// PanelOverlay holding one Frame under the bar's right side
import QtQuick
import qs.components

PanelOverlay {
    id: root

    property alias title: frame.title
    property alias subtitle: frame.subtitle
    property alias sign: frame.sign
    property alias headerRight: frame.headerRight
    property alias frameWidth: frame.width
    property alias frameHeight: frame.height
    default property alias content: frame.content

    Frame {
        id: frame

        anchors.right: parent.right
        anchors.rightMargin: 12
        anchors.top: parent.top
        anchors.topMargin: 56

        // swallow clicks inside the frame
        MouseArea {
            anchors.fill: parent
            z: -1
        }
    }
}
