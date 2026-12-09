// The disk lane as a level meter while something plays: its dashes light from the middle outward as far as the
// music is loud, and a coral peak mark on each side holds the furthest reach, then drifts back in.
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    // loudness 0..1 and the lane's height in this item
    property real level: 0
    property real lane: height / 2
    property real centre: width / 2
    property color sign: Theme.accent
    property color tip: Theme.glitch
    property bool active: true

    readonly property real reach: Math.max(centre, width - centre)
    property real peak: 0
    property double holdUntil: 0
    onLevelChanged: {
        const now = Date.now();
        if (level >= peak) {
            peak = level;
            holdUntil = now + 450;
        } else if (now > holdUntil)
            peak = Math.max(level, peak - 0.012);
    }

    opacity: active ? 1 : 0
    visible: opacity > 0
    Behavior on opacity { NumberAnimation { duration: Tokens.dur(300) } }

    // the lit stretch: a window over dashes laid exactly where the lane's own dashes are
    Item {
        x: root.centre - root.level * root.reach
        width: 2 * root.level * root.reach
        height: root.height
        clip: true

        Shape {
            x: -parent.x
            width: root.width
            height: root.height
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: "transparent"
                strokeColor: Qt.alpha(root.sign, 0.55)
                strokeWidth: 1
                strokeStyle: ShapePath.DashLine
                dashPattern: [2, 4]
                PathPolyline { path: [Qt.point(0, root.lane), Qt.point(root.width, root.lane)] }
            }
        }
    }

    Repeater {
        model: [-1, 1]
        Rectangle {
            required property var modelData
            visible: root.peak > 0.02
            x: root.centre + modelData * root.peak * root.reach - width / 2
            y: root.lane - 1.5
            width: 2
            height: 3
            color: Qt.alpha(root.tip, 0.8)
        }
    }
}
