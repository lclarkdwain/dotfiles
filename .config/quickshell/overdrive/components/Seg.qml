// Segmented block meter; value is 0..100
import QtQuick
import qs.theme

Row {
    id: root

    property int count: 8
    property real value: 0
    property color on: Theme.accentHi
    property color off: Theme.line
    property bool hot: false
    // segments share the meter's width instead of being 5px each; the width must be set from outside
    property bool stretch: false

    spacing: 2

    Repeater {
        model: root.count

        Rectangle {
            required property int index
            width: root.stretch ? (root.width - (root.count - 1) * root.spacing) / root.count : 5
            height: 12
            color: index < Math.round(root.value / 100 * root.count) ? (root.hot ? Theme.alert : root.on) : root.off
            Behavior on color { ColorAnimation { duration: 200 } }
        }
    }
}
