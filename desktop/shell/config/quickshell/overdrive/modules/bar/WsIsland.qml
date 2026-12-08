// The workspaces island: the Workspaces cells without boxes inside one HUD frame. The frame's header bar
// slides over the focused workspace, hairlines drop from it through the frame's edges, and a blueprint grid
// fills the cell; two of its lines, brighter, cross on the active window's icon, or on a special
// workspace's glyph while one is open. Overflow and the special-workspace strip come from Workspaces.
import QtQuick
import QtQuick.Shapes
import qs.theme

Island {
    id: root

    property var barScreen: null
    property real maxWidth: 100000

    readonly property real selX: ws.selW > 0 ? root.contentRow.x + ws.x + ws.selX : -1
    readonly property real selW: ws.selW
    // the active window's icon centre in this island; -1 when the focused workspace has none
    readonly property point mark: {
        const icon = ws.specialMark ?? (ws.focusedCell ? ws.focusedCell.activeIcon : null);
        const deps = [ws.selX, root.width, icon ? icon.x : 0];
        if (!icon || selX < 0 || !deps)
            return Qt.point(-1, -1);
        return icon.mapToItem(root, icon.width / 2, icon.height / 2);
    }
    readonly property real cell: 8

    pad: 4
    headX: selX
    headW: selX >= 0 ? selW : -1

    // the selection, drawn into the frame
    Item {
        parent: root
        z: 0.5
        x: root.selX
        width: root.selW
        height: root.height
        visible: root.selX >= 0

        Behavior on x { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }
        Behavior on width { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }

        Rectangle { anchors.fill: parent; anchors.topMargin: 3; anchors.bottomMargin: 3; color: Qt.alpha(Theme.accent, 0.06) }
        // the blueprint grid, its lines aligned to pass through the active icon's centre
        Item {
            id: grid
            anchors.fill: parent
            anchors.topMargin: 3
            anchors.bottomMargin: 3
            clip: true
            readonly property real ox: root.mark.x >= 0 ? (root.mark.x - root.selX) % root.cell : 0
            readonly property real oy: root.mark.y >= 0 ? (root.mark.y - 3) % root.cell : 0
            Shape {
                preferredRendererType: Shape.CurveRenderer
                ShapePath {
                    fillColor: "transparent"
                    strokeColor: Qt.alpha(Theme.accent, 0.2)
                    strokeWidth: 1
                    PathMultiline {
                        paths: {
                            const out = [], w = grid.width, h = grid.height, c = root.cell;
                            for (let x = grid.ox; x <= w; x += c)
                                out.push([Qt.point(Math.round(x) + 0.5, 0), Qt.point(Math.round(x) + 0.5, h)]);
                            for (let y = grid.oy; y <= h; y += c)
                                out.push([Qt.point(0, Math.round(y) + 0.5), Qt.point(w, Math.round(y) + 0.5)]);
                            return out;
                        }
                    }
                }
            }
        }
        // hairlines through the frame's top and bottom edges
        Rectangle { x: 0; y: -4; width: 1; height: parent.height + 8; color: Qt.alpha(Theme.accent, 0.45) }
        Rectangle { x: parent.width - 1; y: -4; width: 1; height: parent.height + 8; color: Qt.alpha(Theme.accent, 0.45) }
        // corner marks on the frame's bottom edge, mirroring the header bar on the top
        Rectangle { x: 0; y: parent.height - 2; width: 6; height: 2; color: Theme.accentHi }
        Rectangle { x: parent.width - 6; y: parent.height - 2; width: 6; height: 2; color: Theme.accentHi }
    }

    // two grid lines, brighter, crossing on the active window's icon, open where they meet it
    Item {
        parent: root
        z: 0.6
        visible: root.mark.x >= 0
        x: root.selX
        y: 3
        width: root.selW
        height: root.height - 6
        clip: true
        readonly property real cx: Math.round(root.mark.x - root.selX) + 0.5
        readonly property real cy: Math.round(root.mark.y - 3) + 0.5
        readonly property real gap: 11
        // in a special workspace the arms are short ticks, so they never strike through its name
        readonly property real armStart: ws.specialMark ? cx - gap - 6 : 0
        readonly property real armEnd: ws.specialMark ? cx + gap + 6 : width

        Behavior on x { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }

        Shape {
            id: crossShape
            preferredRendererType: Shape.CurveRenderer
            readonly property Item box: parent
            ShapePath {
                fillColor: "transparent"
                strokeColor: Qt.alpha(Theme.accentHi, 0.6)
                strokeWidth: 1
                PathMultiline {
                    paths: {
                        const b = crossShape.box, x = b.cx, y = b.cy, g = b.gap;
                        return [
                            [Qt.point(b.armStart, y), Qt.point(x - g, y)], [Qt.point(x + g, y), Qt.point(b.armEnd, y)],
                            [Qt.point(x, 0), Qt.point(x, y - g)], [Qt.point(x, y + g), Qt.point(x, b.height)]
                        ];
                    }
                }
            }
        }
    }

    // the numbers and icons over the grid and crosshair
    Binding { target: root.contentRow; property: "z"; value: 1 }

    Workspaces {
        id: ws
        barScreen: root.barScreen
        framed: false
        slash: false
        maxWidth: root.maxWidth - 2 * root.pad
        anchors.verticalCenter: parent.verticalCenter
    }
}
