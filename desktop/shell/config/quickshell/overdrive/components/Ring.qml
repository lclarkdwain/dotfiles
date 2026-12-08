// Ring gauge for readout panels: a segmented arc filled to value (0..100) over a faint track, an inner
// dotted ring and short hairline guides on the axes. The value text sits in the middle, from the caller.
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    property real value: 0
    property color color: Theme.accent
    property bool hot: false
    property color hotColor: Theme.warn
    property real thickness: Tokens.px(6)
    // the arc's sweep in degrees, starting from the top and running clockwise
    property real sweep: 270
    default property alias content: centre.data

    readonly property real radius: Math.min(width, height) / 2 - thickness - Tokens.px(10)
    readonly property real shown: Math.max(0, Math.min(100, value))
    readonly property color ink: hot ? hotColor : color
    property real drawn: shown

    Behavior on drawn { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }

    implicitWidth: Tokens.px(180)
    implicitHeight: Tokens.px(180)

    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer

        // outer hairline
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.ink, Tokens.holoAlpha)
            strokeWidth: Tokens.hair
            PathAngleArc {
                centerX: root.width / 2
                centerY: root.height / 2
                radiusX: root.radius + root.thickness + Tokens.px(6)
                radiusY: radiusX
                startAngle: 0
                sweepAngle: 360
            }
        }

        // track, then the lit part
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.ink, 0.15)
            strokeWidth: root.thickness
            capStyle: ShapePath.FlatCap
            strokeStyle: ShapePath.DashLine
            dashPattern: [1.2, 0.6]
            PathAngleArc {
                centerX: root.width / 2
                centerY: root.height / 2
                radiusX: root.radius
                radiusY: root.radius
                startAngle: -90
                sweepAngle: root.sweep
            }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: root.ink
            strokeWidth: root.thickness
            capStyle: ShapePath.FlatCap
            strokeStyle: ShapePath.DashLine
            dashPattern: [1.2, 0.6]
            PathAngleArc {
                centerX: root.width / 2
                centerY: root.height / 2
                radiusX: root.radius
                radiusY: root.radius
                startAngle: -90
                sweepAngle: root.sweep * root.drawn / 100
            }
        }

        // inner dotted ring
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.ink, Tokens.holoAlpha * 1.3)
            strokeWidth: Tokens.hair
            strokeStyle: ShapePath.DashLine
            dashPattern: [1, 5]
            PathAngleArc {
                centerX: root.width / 2
                centerY: root.height / 2
                radiusX: root.radius - root.thickness - Tokens.px(8)
                radiusY: radiusX
                startAngle: 0
                sweepAngle: 360
            }
        }

        // axis guides crossing the outer ring
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.ink, Tokens.holoAlpha * 1.3)
            strokeWidth: Tokens.hair
            PathMultiline {
                paths: {
                    const cx = root.width / 2, cy = root.height / 2, a = root.radius + root.thickness, b = a + Tokens.px(14);
                    return [[Qt.point(cx - b, cy), Qt.point(cx - a + 2, cy)], [Qt.point(cx + a - 2, cy), Qt.point(cx + b, cy)], [Qt.point(cx, cy - b), Qt.point(cx, cy - a + 2)]];
                }
            }
        }
    }

    Item {
        id: centre
        anchors.centerIn: parent
        width: childrenRect.width
        height: childrenRect.height
    }
}
