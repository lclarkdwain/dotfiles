// Panel outline drawn like a circuit trace: cut top-right and bottom-left corners, a slash run in the
// bottom edge and stripes in the lower cut, in the panel's sign colour. A sub frame is a plain rectangle
// with a short slash run in its top edge, for cards inside a panel.
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    property bool sub: false
    property color sign: Theme.accent
    property color fill: Qt.alpha(Theme.bg, 0.95)
    property real cut: 16
    // the top-right cut on its own, for a frame that holds something in that corner
    property real cutTop: cut

    readonly property var g: sub ? subGeometry(width, height) : mainGeometry(width, height, Math.min(cut, width / 3, height / 3), Math.min(cutTop, width / 3, height / 3))

    // slanted strokes standing in for a stretch of edge: ----/////----
    function hSlashes(x1, x2, y) {
        const out = [];
        for (let x = x1; x + 3.5 <= x2; x += 5)
            out.push([Qt.point(x, y + 3.5), Qt.point(x + 3.5, y - 3.5)]);
        return out;
    }

    // fill: the closed shape; runs: the outline as open stretches; slashes: slash runs and corner stripes
    function mainGeometry(w, h, c, t) {
        const L = 0.5, T = 0.5, R = w - 0.5, B = h - 0.5;
        const P = (x, y) => Qt.point(x, y);
        const b = Math.round(0.84 * w), a = b - Math.min(Math.round(0.16 * w), 70);
        // stripes in the lower cut, parallel to it
        const stripes = [];
        for (let k = 4; k < c - 2; k += 4)
            stripes.push([P(L, B - c + k), P(L + c - k, B)]);
        return {
            fill: [P(L, T), P(R - t, T), P(R, T + t), P(R, B), P(L + c, B), P(L, B - c)],
            runs: [[P(b + 2, B), P(R, B), P(R, T + t), P(R - t, T), P(L, T), P(L, B - c), P(L + c, B), P(a - 2, B)]],
            slashes: hSlashes(a + 2, b - 2, B).concat(stripes)
        };
    }

    function subGeometry(w, h) {
        const L = 0.5, T = 0.5, R = w - 0.5, B = h - 0.5;
        const P = (x, y) => Qt.point(x, y);
        const a = R - 52, b = R - 14;
        return {
            fill: [P(L, T), P(R, T), P(R, B), P(L, B)],
            runs: [[P(b + 2, T), P(R, T), P(R, B), P(L, B), P(L, T), P(a - 2, T)]],
            slashes: hSlashes(a + 2, b - 2, T)
        };
    }

    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            fillColor: root.fill
            strokeColor: "transparent"
            PathPolyline { path: root.g.fill.concat([root.g.fill[0]]) }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, root.sub ? 0.35 : 0.55)
            strokeWidth: 1.2
            joinStyle: ShapePath.MiterJoin
            PathMultiline { paths: root.g.runs }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: root.sign
            strokeWidth: 1.5
            PathMultiline { paths: root.g.slashes }
        }
    }
}
