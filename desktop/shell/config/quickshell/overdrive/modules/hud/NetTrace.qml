// The HUD's network trace: download stepped above a centre axis and upload below it, both scaled to the
// busiest reading shown, with the readout on the left and time ticks along the axis
import QtQuick
import qs.components
import qs.services
import qs.theme

Item {
    id: root

    property var down: []
    property var up: []
    // bytes per second shown in the readouts
    property real rateIn: Sensors.rxRate
    property real rateOut: Sensors.txRate
    property color sign: Theme.accent
    property int samples: 60
    readonly property real readW: Tokens.px(112)
    readonly property real scaleW: Tokens.px(56)
    readonly property real peak: Math.max(1024, ...(down || []), ...(up || []))

    height: Tokens.px(96)

    Txt { y: Tokens.s1; role: "caption"; text: "↓ IN"; color: Qt.alpha(root.sign, 0.8) }
    Txt { y: Tokens.px(14); role: "value"; font.pixelSize: Tokens.px(22); text: Sensors.bytes(root.rateIn); color: Theme.bright }
    Txt { y: Tokens.px(50); role: "caption"; text: "↑ OUT"; color: Qt.alpha(root.sign, 0.8) }
    Txt { y: Tokens.px(63); role: "value"; font.pixelSize: Tokens.px(22); text: Sensors.bytes(root.rateOut); color: Theme.fg }

    Canvas {
        id: plot

        x: root.readW
        width: root.width - root.readW - root.scaleW
        height: root.height

        property var d: root.down
        property var u: root.up
        onDChanged: requestPaint()
        onUChanged: requestPaint()
        onWidthChanged: requestPaint()

        onPaint: {
            const c = getContext("2d");
            c.reset();
            const mid = Math.round(height / 2) - 0.5, half = height / 2 - 2, step = width / root.samples;
            const h = val => Math.round(Math.min(1, val / root.peak) * half);
            c.lineWidth = 1;
            c.strokeStyle = Qt.alpha(root.sign, 0.12);
            for (const gy of [Math.round(mid - half) + 0.5, Math.round(mid + half) - 0.5]) {
                c.beginPath();
                c.moveTo(0, gy);
                c.lineTo(width, gy);
                c.stroke();
            }
            c.strokeStyle = Qt.alpha(root.sign, 0.45);
            c.beginPath();
            c.moveTo(0, mid);
            c.lineTo(width, mid);
            c.stroke();
            const draw = (v, dir, ink, fill) => {
                if (!v || v.length < 2)
                    return;
                const x0 = width - v.length * step;
                c.beginPath();
                c.moveTo(x0, mid);
                v.forEach((val, i) => {
                    c.lineTo(x0 + i * step, mid + dir * h(val));
                    c.lineTo(x0 + (i + 1) * step, mid + dir * h(val));
                });
                c.lineTo(width, mid);
                c.closePath();
                c.fillStyle = fill;
                c.fill();
                c.beginPath();
                v.forEach((val, i) => {
                    const a = x0 + i * step;
                    if (i)
                        c.lineTo(a, mid + dir * h(val));
                    else
                        c.moveTo(a, mid + dir * h(val));
                    c.lineTo(a + step, mid + dir * h(val));
                });
                c.strokeStyle = ink;
                c.stroke();
            };
            draw(root.down, -1, root.sign, Qt.alpha(root.sign, 0.14));
            draw(root.up, 1, Qt.alpha(root.sign, 0.6), Qt.alpha(root.sign, 0.07));
        }
    }

    // time ticks on the axis, NOW the taller one on the right
    Repeater {
        model: 6
        Rectangle {
            required property int index
            x: plot.x + plot.width * index / 5 - (index === 5 ? 1 : 0)
            y: Math.round(plot.height / 2) - height / 2
            width: 1
            height: index === 5 ? Tokens.px(8) : Tokens.px(4)
            color: Qt.alpha(root.sign, index === 5 ? 0.8 : 0.45)
        }
    }

    // the scale: the busiest reading up and down, zero on the axis
    Item {
        x: plot.x + plot.width
        width: root.scaleW
        height: plot.height

        Rectangle { width: 1; height: parent.height; color: Qt.alpha(root.sign, 0.35) }
        Repeater {
            model: [[2, root.peak], [plot.height / 2, 0], [plot.height - 2, root.peak]]
            Item {
                required property var modelData
                y: Math.round(modelData[0]) - 1
                Rectangle { width: Tokens.px(4); height: 1; color: Qt.alpha(root.sign, 0.5) }
                Txt {
                    x: Tokens.px(7)
                    y: -height / 2
                    role: "caption"
                    font.pixelSize: Tokens.px(9)
                    text: parent.modelData[1] > 0 ? Sensors.bytes(parent.modelData[1]) : "0"
                    color: Qt.alpha(root.sign, 0.45)
                }
            }
        }
    }
}
