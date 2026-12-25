// One light on a Spine path: launched with a trip time, a length and a strength, it travels once and goes
import QtQuick

Item {
    id: light

    required property Item spine
    property var path: []
    // run from the path's end to its start
    property bool reverse: false
    property color color: "white"
    property real strokeWidth: 1.5
    property real t: -1
    property real size: 0.02
    property real strength: 1
    property real start: 0
    property real duration: 1
    readonly property bool busy: t >= 0

    function launch(duration: real, lengthPx: real, pathLength: real, power: real) {
        size = lengthPx / Math.max(1, pathLength);
        strength = power;
        light.duration = duration;
        start = Date.now();
        t = 0;
    }

    // the path as straight runs, worked out once per path, not per frame
    readonly property var runs: {
        const out = [];
        let at = 0;
        for (let i = 1; i < path.length; i++) {
            const p = path[i - 1], dx = path[i].x - p.x, dy = path[i].y - p.y, len = Math.hypot(dx, dy);
            if (len === 0)
                continue;
            out.push({ at, len, x: p.x, y: p.y, ux: dx / len, uy: dy / len, deg: Math.atan2(dy, dx) * 180 / Math.PI });
            at += len;
        }
        return out;
    }

    // lay the light along the path at t; it enters and leaves the path whole
    function place() {
        let n = 0;
        if (busy && runs.length) {
            const last = runs[runs.length - 1], total = last.at + last.len;
            const head = t * (1 + size), from = reverse ? 1 - head : head - size;
            const a = Math.max(0, from) * total, b = Math.min(1, from + size) * total;
            for (const r of runs) {
                const s = Math.max(a, r.at), e = Math.min(b, r.at + r.len);
                if (e <= s)
                    continue;
                const bar = bars.itemAt(n);
                if (!bar)
                    break;
                bar.x = r.x + r.ux * (s - r.at);
                bar.y = r.y + r.uy * (s - r.at) - strokeWidth / 2;
                bar.width = e - s;
                bar.rotation = r.deg;
                n++;
            }
        }
        for (let i = 0; i < bars.count; i++)
            bars.itemAt(i).visible = i < n;
    }
    onTChanged: place()

    onBusyChanged: spine.moving += busy ? 1 : -1

    Connections {
        target: light.spine
        enabled: light.busy
        function onTick(now) {
            const k = (now - light.start) / light.duration;
            // eased in and out like a sine; k < 0 means the clock was set back, so the trip ends
            light.t = k < 0 || k >= 1 ? -1 : (1 - Math.cos(Math.PI * k)) / 2;
        }
    }

    // one plain rectangle per straight run: moving them each frame is cheap, where a vector shape would be
    // rebuilt every frame
    Repeater {
        id: bars
        model: 8
        Rectangle {
            visible: false
            height: light.strokeWidth
            transformOrigin: Item.Left
            antialiasing: rotation % 90 !== 0
            color: Qt.alpha(light.color, light.strength)
        }
    }
}
