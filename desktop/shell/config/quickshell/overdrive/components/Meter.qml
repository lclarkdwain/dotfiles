// Segment meter, straight segments, the first value% lit; value runs 0..100. Vertical fills from the
// bottom. busy runs a lit block back and forth for work of unknown length.
import QtQuick
import qs.theme

Item {
    id: root

    property int count: 8
    property real value: 0
    property bool vertical: false
    property color color: Theme.accentHi
    property color off: Theme.line
    // lit segments turn hotColor, as for a high reading
    property bool hot: false
    property color hotColor: Theme.warn
    property bool busy: false
    // segments share the length set from outside instead of being `thickness` each
    property bool stretch: false
    property real thickness: 5
    property real spacing: 2

    readonly property int lit: Math.round(Math.max(0, Math.min(100, value)) / 100 * count)
    readonly property real length: vertical ? height : width
    readonly property real segment: stretch ? (length - (count - 1) * spacing) / count : thickness
    // busy: where the lit block of three starts
    property int sweep: 0

    implicitWidth: vertical ? 12 : count * thickness + (count - 1) * spacing
    implicitHeight: vertical ? count * thickness + (count - 1) * spacing : 12

    function isLit(i: int): bool {
        if (busy)
            return i >= sweep && i < sweep + 3;
        return vertical ? i >= count - lit : i < lit;
    }

    SequentialAnimation on sweep {
        running: root.busy && Tokens.motion > 0
        loops: Animation.Infinite
        NumberAnimation { from: 0; to: Math.max(0, root.count - 3); duration: Tokens.pulse }
        NumberAnimation { from: Math.max(0, root.count - 3); to: 0; duration: Tokens.pulse }
    }

    Repeater {
        model: root.count

        Rectangle {
            required property int index

            x: root.vertical ? 0 : index * (root.segment + root.spacing)
            y: root.vertical ? index * (root.segment + root.spacing) : 0
            width: root.vertical ? root.width : root.segment
            height: root.vertical ? root.segment : root.height
            color: !root.isLit(index) ? root.off : root.hot ? root.hotColor : root.color

            Behavior on color { ColorAnimation { duration: Tokens.snap } }
        }
    }
}
