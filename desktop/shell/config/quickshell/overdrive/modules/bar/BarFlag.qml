// A toggle's icon on the bar, shown only while the toggle is on; a click turns it off
import QtQuick
import qs.theme

Text {
    property bool on: false
    signal tapped

    visible: on
    color: Theme.accentHi
    font.family: Theme.icon
    font.pixelSize: 16
    anchors.verticalCenter: parent ? parent.verticalCenter : undefined

    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: parent.tapped() }
}
