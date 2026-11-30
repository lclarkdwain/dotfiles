// Block meter: a strip of small segments, the first value% of them lit; value runs 0..100
import QtQuick
import qs.theme

Item {
    id: meter

    property int count: 8
    property real value: 0
    property color on: Theme.accentHi
    property color off: Theme.line
    // lit segments turn the alert colour
    property bool hot: false
    // fill the width set from outside instead of using 5px segments
    property bool stretch: false
    property real spacing: 2

    readonly property int lit: Math.round(Math.max(0, Math.min(100, value)) / 100 * count)
    readonly property real segment: stretch ? (width - (count - 1) * spacing) / count : 5

    implicitWidth: count * 5 + (count - 1) * spacing
    implicitHeight: 12

    Repeater {
        model: meter.count

        Rectangle {
            required property int index

            x: index * (meter.segment + meter.spacing)
            width: meter.segment
            height: meter.height
            color: index >= meter.lit ? meter.off : meter.hot ? Theme.alert : meter.on

            Behavior on color { ColorAnimation { duration: 140 } }
        }
    }
}
