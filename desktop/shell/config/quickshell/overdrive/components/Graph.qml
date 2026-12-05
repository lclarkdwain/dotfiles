// Sparkline of recent values; scaled to max, or to the largest value when max is 0
import QtQuick
import qs.theme

Canvas {
    id: root

    property var values: []
    property real max: 100
    property color stroke: Theme.accent
    property color fill: Qt.alpha(Theme.accent, 0.15)
    property int samples: 60

    onValuesChanged: requestPaint()
    onWidthChanged: requestPaint()
    onHeightChanged: requestPaint()

    onPaint: {
        const c = getContext("2d");
        c.reset();
        // faint baseline grid
        c.strokeStyle = Qt.alpha(Theme.line, 0.9);
        c.lineWidth = 1;
        for (let i = 1; i < 4; i++) {
            const gy = Math.round(height * i / 4) + 0.5;
            c.beginPath();
            c.moveTo(0, gy);
            c.lineTo(width, gy);
            c.stroke();
        }
        const v = values || [];
        if (v.length < 2)
            return;
        const top = max > 0 ? max : Math.max(1, ...v);
        const step = width / (samples - 1);
        const x0 = width - (v.length - 1) * step;
        const y = val => height - Math.min(1, val / top) * (height - 2) - 1;
        c.beginPath();
        c.moveTo(x0, height);
        v.forEach((val, i) => c.lineTo(x0 + i * step, y(val)));
        c.lineTo(width, height);
        c.closePath();
        c.fillStyle = fill;
        c.fill();
        c.beginPath();
        v.forEach((val, i) => i ? c.lineTo(x0 + i * step, y(val)) : c.moveTo(x0, y(val)));
        c.strokeStyle = stroke;
        c.lineWidth = 1.5;
        c.stroke();
    }
}
