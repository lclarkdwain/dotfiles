// A bar island: one group in its own HUD frame. A dark body with a tinted panel inset for depth, a bold
// header bar and dot markers on the top edge, a hatched cut corner, glowing frame lines, the group's gauges
// as bold segments inside along the bottom, and an optional faint fill for slow readings. Hover flickers the
// frame and lights it in the island's own colour.
import QtQuick
import QtQuick.Effects
import QtQuick.Shapes
import qs.services
import qs.theme

Item {
    id: root

    default property alias content: row.data
    property color sign: Theme.accent
    property color marker: Theme.glitch
    // a red square in the top-right corner, only for news the island would not otherwise show
    property bool attention: false
    // [{ value: 0..100, color, hot }]; the first rides the bottom, a second sits thinner above it
    property var gauges: []
    // { value: 0..100, color, hot }: a faint fill across the inner panel from the left, for slow readings
    property var fill: null
    property bool interactive: false
    property real pad: 12
    property real spacing: 8
    // where the header bar sits; negative keeps it after the cut corner
    property real headX: -1
    property real headW: -1
    readonly property Item contentRow: row
    readonly property bool hovered: hover.hovered
    readonly property bool lit: interactive && hovered
    property real flicker: 1
    // the border visualiser's lift with the bass, 0..1: lines and glow only, so the content stays readable
    readonly property real surge: Config.bar.visualiserBorders && Media.playing ? Media.pulse : 0

    signal clicked(var mouse)
    signal wheeled(var wheel)

    implicitWidth: row.implicitWidth + 2 * pad
    implicitHeight: 32

    readonly property real c: 7
    readonly property real w: width
    readonly property real h: height
    readonly property color line: lineOf(sign)
    // with a fill, the outline is in the fill's colour as far as the fill reaches
    readonly property real split: fill !== null ? fillClip.width : 0
    function lineOf(c: color): color {
        return Qt.alpha(lit ? Qt.lighter(c, 1.35) : surge > 0 ? Qt.lighter(c, 1 + 0.35 * surge) : c, Math.max(lit ? 0.95 : 0.55, 0.55 + 0.45 * surge) * flicker);
    }
    readonly property real head: headW >= 0 ? headW : Math.min(w * 0.4, 44)
    readonly property real headAt: headX >= 0 ? headX : c

    function g(i: int): var {
        const x = gauges[i];
        return x ? { value: Math.max(0, Math.min(100, x.value)), color: x.hot ? Theme.warn : (x.color ?? sign) } : null;
    }
    function outline(inset: real): var {
        const i = inset, c = root.c;
        return [Qt.point(c + i, i), Qt.point(w - i, i), Qt.point(w - i, h - c - i), Qt.point(w - c - i, h - i), Qt.point(i, h - i), Qt.point(i, c + i), Qt.point(c + i, i)];
    }

    onLitChanged: {
        if (lit && Config.style.glitch)
            flickerAnim.restart();
        else {
            flickerAnim.stop();
            flicker = 1;
        }
    }

    SequentialAnimation {
        id: flickerAnim
        PropertyAction { target: root; property: "flicker"; value: 0.1 }
        PauseAnimation { duration: 40 }
        PropertyAction { target: root; property: "flicker"; value: 1 }
        PauseAnimation { duration: 50 }
        PropertyAction { target: root; property: "flicker"; value: 0.15 }
        PauseAnimation { duration: 70 }
        PropertyAction { target: root; property: "flicker"; value: 0.9 }
        PauseAnimation { duration: 40 }
        PropertyAction { target: root; property: "flicker"; value: 0.3 }
        PauseAnimation { duration: 50 }
        PropertyAction { target: root; property: "flicker"; value: 1 }
    }

    // below the content, so items inside can take their own clicks
    MouseArea {
        anchors.fill: parent
        enabled: root.interactive
        acceptedButtons: Qt.AllButtons
        cursorShape: Qt.PointingHandCursor
        onClicked: m => root.clicked(m)
        onWheel: w => root.wheeled(w)
    }
    HoverHandler { id: hover }

    // body, then a tinted panel inset for depth
    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: Qt.alpha(Theme.bg, 0.72)
            strokeColor: "transparent"
            PathPolyline { path: root.outline(0) }
        }
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.12)
            strokeWidth: 1
            PathPolyline { path: root.outline(3) }
        }
    }

    // the panel's tint, only where the fill has not reached, so the two colours never mix
    Item {
        x: fillClip.visible ? fillClip.width : 0
        width: root.w - x
        height: root.h
        clip: true

        Shape {
            x: -parent.x
            width: root.w
            height: root.h
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: Qt.alpha(root.sign, root.lit ? 0.16 : 0.08)
                strokeColor: "transparent"
                PathPolyline { path: root.outline(3) }
            }
        }
    }

    // the fill, clipped to its share of the inner panel
    Item {
        id: fillClip
        visible: root.fill !== null
        readonly property real value: root.fill ? Math.max(0, Math.min(100, root.fill.value)) : 0
        readonly property color tint: root.fill ? (root.fill.hot ? Theme.warn : root.fill.color) : "transparent"
        x: 0
        width: 3 + (root.w - 6) * value / 100
        height: root.h
        clip: true

        Behavior on width { NumberAnimation { duration: 800; easing.type: Easing.OutCubic } }

        Shape {
            width: root.w
            height: root.h
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: Qt.alpha(fillClip.tint, root.fill && root.fill.hot ? 0.24 : 0.13)
                strokeColor: "transparent"
                PathPolyline { path: root.outline(3) }
            }
        }
    }

    // the lines that glow
    Item {
        anchors.fill: parent
        layer.enabled: true
        layer.effect: MultiEffect {
            shadowEnabled: true
            shadowColor: root.sign
            shadowOpacity: root.lit ? 0.9 : 0.55 + 0.4 * root.surge
            shadowBlur: 0.5
            shadowHorizontalOffset: 0
            shadowVerticalOffset: 0
            blurMax: 10
        }

        // the outline past the split (all of it without a fill)
        Item {
            x: root.split
            y: -10
            width: root.w - root.split + 10
            height: root.h + 20
            clip: true
            Shape {
                x: -parent.x
                y: 10
                width: root.w
                height: root.h
                preferredRendererType: Shape.CurveRenderer
                ShapePath {
                    fillColor: "transparent"
                    strokeColor: root.line
                    strokeWidth: 1 + 0.5 * root.surge
                    PathPolyline { path: root.outline(0.5) }
                }
            }
        }

        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            // hatching in the cut bottom-right corner
            ShapePath {
                fillColor: "transparent"
                strokeColor: Qt.alpha(root.sign, 0.7 * root.flicker)
                strokeWidth: 1
                PathMultiline {
                    paths: [3, 6, 9].map(d => [Qt.point(root.w - root.c - 3 + d, root.h - 1), Qt.point(root.w - 1, root.h - root.c - 3 + d)].map(p => Qt.point(Math.min(p.x, root.w - 1), Math.min(p.y, root.h - 1))))
                }
            }
        }

        // the header bar and its dots past the split
        Item {
            x: root.split
            width: root.w - root.split
            height: 4
            clip: true
            Item {
                x: -parent.x
                width: root.w
                height: 4

                Rectangle {
                    x: root.headAt
                    width: root.head
                    height: 3
                    color: Qt.alpha(root.surge > 0 ? Qt.lighter(root.sign, 1 + 0.4 * root.surge) : root.sign, 0.9 * root.flicker)
                    Behavior on x { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }
                    Behavior on width { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }
                }

                Row {
                    x: root.headX >= 0 ? root.w - 22 : root.c + root.head + 4
                    y: 0.5
                    spacing: 2
                    Repeater { model: 3; Rectangle { width: 2; height: 2; color: Qt.alpha(root.sign, 0.8 * root.flicker) } }
                }
            }
        }
    }

    // the outline up to the split, in the fill's colour with a glow of its own
    Item {
        visible: root.split > 0
        x: -10
        y: -10
        width: root.split + 10
        height: root.h + 20
        clip: true
        Item {
            x: 10
            y: 10
            width: root.w
            height: root.h
            layer.enabled: true
            layer.effect: MultiEffect {
                shadowEnabled: true
                shadowColor: fillClip.tint
                shadowOpacity: root.lit ? 0.9 : 0.55 + 0.4 * root.surge
                shadowBlur: 0.5
                shadowHorizontalOffset: 0
                shadowVerticalOffset: 0
                blurMax: 10
            }
            Shape {
                anchors.fill: parent
                preferredRendererType: Shape.CurveRenderer
                ShapePath {
                    fillColor: "transparent"
                    strokeColor: root.lineOf(fillClip.tint)
                    strokeWidth: 1 + 0.5 * root.surge
                    PathPolyline { path: root.outline(0.5) }
                }
            }

            Rectangle {
                x: root.headAt
                width: root.head
                height: 3
                color: Qt.alpha(root.surge > 0 ? Qt.lighter(fillClip.tint, 1 + 0.4 * root.surge) : fillClip.tint, 0.9 * root.flicker)
                Behavior on x { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }
                Behavior on width { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }
            }

            Row {
                x: root.headX >= 0 ? root.w - 22 : root.c + root.head + 4
                y: 0.5
                spacing: 2
                Repeater { model: 3; Rectangle { width: 2; height: 2; color: Qt.alpha(fillClip.tint, 0.8 * root.flicker) } }
            }
        }
    }

    Rectangle {
        visible: root.attention
        x: root.w - 8
        y: 4
        width: 4
        height: 4
        color: root.marker
    }

    Repeater {
        model: Math.min(2, root.gauges.length)
        Item {
            id: gauge
            required property int index
            readonly property var gg: root.g(index)
            readonly property int n: Math.max(1, Math.floor(width / 5))
            x: 6
            y: index === 0 ? root.h - 6 : root.h - 9
            width: root.w - root.c - 12
            height: index === 0 ? 3 : 1
            Repeater {
                model: gauge.n
                Rectangle {
                    required property int index
                    x: index * 5
                    width: 4
                    height: gauge.height
                    color: index < Math.round(gauge.gg.value / 100 * gauge.n) ? Qt.alpha(gauge.gg.color, root.flicker) : Qt.alpha(gauge.gg.color, 0.14)
                }
            }
        }
    }

    Row {
        id: row
        anchors.centerIn: parent
        anchors.verticalCenterOffset: root.gauges.length > 0 ? -2 : 0
        spacing: root.spacing
        opacity: 0.35 + 0.65 * root.flicker
    }
}
