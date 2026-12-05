// Vertical segmented meter with a label below and the value above; value is 0..100
import QtQuick
import qs.theme

Column {
    id: root

    property string label: ""
    property real value: 0
    property string text: Math.round(value)
    property int count: 14
    property bool hot: false
    property color on: Theme.accentHi

    spacing: 6

    Text {
        anchors.horizontalCenter: parent.horizontalCenter
        text: root.text
        color: root.hot ? Theme.alert : Theme.fg
        font.family: Theme.mono
        font.pixelSize: 13
        font.bold: true
    }

    Column {
        anchors.horizontalCenter: parent.horizontalCenter
        spacing: 2

        Repeater {
            model: root.count

            Rectangle {
                required property int index
                // segments fill from the bottom
                readonly property bool lit: root.count - 1 - index < Math.round(root.value / 100 * root.count)
                width: 22
                height: 6
                color: lit ? (root.hot ? Theme.alert : root.on) : Theme.line
                Behavior on color { ColorAnimation { duration: 200 } }
            }
        }
    }

    Key {
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.verticalCenter: undefined
        text: root.label
    }
}
