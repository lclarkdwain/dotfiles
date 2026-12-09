// The orbit round the lock's clock, after Today's dial: faint blurred arcs at the back, then broken arcs, pips,
// outlined wedge panels and radial dividers turning slowly both ways. On unlock each layer is turned by turns[i]
// degrees, like a vault dial, and broken down into atoms by dust[i], 0..1.
import QtQuick
import QtQuick.Effects
import QtQuick.Shapes
import qs.components
import qs.theme

Item {
    id: root

    property color sign: Theme.accent
    property var turns: [0, 0, 0]
    property var dust: [0, 0, 0]

    readonly property real r: width / 2

    // points along an arc at radius k of r, from degree a to b (0 at 12, clockwise)
    function arc(k, a, b) {
        const pts = [], n = Math.max(2, Math.ceil(Math.abs(b - a) / 3));
        for (let i = 0; i <= n; i++) {
            const t = (a + (b - a) * i / n - 90) * Math.PI / 180;
            pts.push(Qt.point(r + Math.cos(t) * r * k, r + Math.sin(t) * r * k));
        }
        return pts;
    }
    function at(deg, k) {
        const t = (deg - 90) * Math.PI / 180;
        return Qt.point(r + Math.cos(t) * r * k, r + Math.sin(t) * r * k);
    }
    // a closed annular wedge between radii k1 and k2, from degree a to b
    function wedge(k1, k2, a, b) {
        const out = arc(k1, a, b).concat(arc(k2, b, a));
        out.push(out[0]);
        return out;
    }

    // one turning layer: its idle spin plus the unlock's turn, breaking down into atoms
    component Layer: Atomize {
        id: layer
        property int index: 0
        property int period: 120000
        property int dir: 1
        property real spin: 0
        anchors.fill: parent
        progress: root.dust[index] ?? 0
        tint: root.sign
        rotation: spin + (root.turns[index] ?? 0)
        NumberAnimation on spin { running: root.visible; loops: Animation.Infinite; from: 0; to: 360 * layer.dir; duration: layer.period }
    }

    // ---- back: wide faint arcs, out of focus
    Layer {
        index: 0
        period: 160000
        opacity: 0.3
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            layer.enabled: true
            layer.effect: MultiEffect { blurEnabled: true; blur: 0.5; blurMax: 24 }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 10
                capStyle: ShapePath.FlatCap
                PathMultiline { paths: [root.arc(0.9, 200, 290), root.arc(0.9, 20, 70), root.arc(0.86, 110, 170)] }
            }
        }
    }

    // ---- middle, clockwise: broken outer arcs, pips, outlined wedge panels
    Layer {
        index: 1
        period: 120000
        opacity: 0.65
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            layer.enabled: true
            layer.effect: MultiEffect { shadowEnabled: true; shadowColor: root.sign; shadowOpacity: 0.6; shadowBlur: 0.4; shadowHorizontalOffset: 0; shadowVerticalOffset: 0; blurMax: 12 }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 1
                PathMultiline { paths: [root.arc(1.0, -70, 30), root.arc(1.0, 60, 150), root.arc(1.0, 175, 260), root.arc(0.98, 280, 330)] }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 4
                capStyle: ShapePath.FlatCap
                PathMultiline { paths: [root.arc(0.98, 36, 54), root.arc(1.0, 268, 276), root.arc(0.98, 154, 168)] }
            }
            ShapePath {
                fillColor: Qt.alpha(root.sign, 0.06)
                strokeColor: root.sign
                strokeWidth: 1
                PathPolyline { path: root.wedge(0.84, 0.95, 48, 74) }
            }
            ShapePath {
                fillColor: Qt.alpha(root.sign, 0.06)
                strokeColor: root.sign
                strokeWidth: 1
                PathPolyline { path: root.wedge(0.84, 0.95, 212, 232) }
            }
        }
    }

    // ---- middle, counter-clockwise: radial dividers and a broken ring with pips
    Layer {
        period: 90000
        dir: -1
        index: 2
        opacity: 0.65
        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            layer.enabled: true
            layer.effect: MultiEffect { shadowEnabled: true; shadowColor: root.sign; shadowOpacity: 0.6; shadowBlur: 0.4; shadowHorizontalOffset: 0; shadowVerticalOffset: 0; blurMax: 12 }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 1
                PathMultiline { paths: [45, 135, 225, 315].map(a => [root.at(a, 0.8), root.at(a, 0.99)]) }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 1
                PathMultiline { paths: [root.arc(0.92, 0, 140), root.arc(0.92, 160, 330)] }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.sign
                strokeWidth: 3
                capStyle: ShapePath.FlatCap
                PathMultiline { paths: [root.arc(0.92, 140, 146), root.arc(0.92, 150, 154), root.arc(0.92, 330, 336)] }
            }
        }
    }
}
