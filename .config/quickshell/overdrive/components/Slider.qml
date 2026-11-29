// Segmented slider filling its width; value is 0..100, emits moved() on click, drag or scroll
import QtQuick
import qs.theme

Item {
    id: root

    property real value: 0
    property int count: 24
    property color on: Theme.accent
    property bool dim: false
    signal moved(real value)

    implicitWidth: 220
    implicitHeight: 14

    Row {
        anchors.fill: parent
        spacing: 2

        Repeater {
            model: root.count

            Rectangle {
                required property int index
                width: (root.width - (root.count - 1) * 2) / root.count
                height: root.height
                color: index < Math.round(root.value / 100 * root.count) ? (root.dim ? Theme.dim : root.on) : Theme.line
            }
        }
    }

    MouseArea {
        anchors.fill: parent
        anchors.topMargin: -6
        anchors.bottomMargin: -6
        cursorShape: Qt.PointingHandCursor
        function set(x) { root.moved(Math.max(0, Math.min(100, x / width * 100))); }
        onPressed: m => set(m.x)
        onPositionChanged: m => { if (pressed) set(m.x); }
        onWheel: w => root.moved(Math.max(0, Math.min(100, root.value + (w.angleDelta.y > 0 ? 5 : -5))))
    }
}
