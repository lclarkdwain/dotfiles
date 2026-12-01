// Audio as a solid waveform behind the clock: a faint coral outer layer and an inner one running coral to a hot
// amber core, cut by scanlines; a strong beat jolts the inner layer sideways and flashes it cyan
import QtQuick
import QtQuick.Effects
import QtQuick.Shapes
import qs.services
import qs.theme

Item {
    id: root

    property int samples: 96
    // Media.levels mirrored, so the bass sits in the middle
    readonly property var bands: {
        const l = Media.levels.map(v => Math.max(0, Math.min(100, v)) / 100);
        return l.slice().reverse().concat(l);
    }
    readonly property real energy: Media.levels.length ? Media.levels.slice(0, 8).reduce((a, b) => a + b, 0) / 800 : 0
    property real lastEnergy: 0
    // horizontal offset of the inner layer; jumps on a beat, then settles
    property real jolt: 0

    // smooth level at x (0..1) across the mirrored bands, shaped by a bell so it is tallest at the centre
    function amp(x) {
        const n = bands.length;
        if (n === 0)
            return 0;
        const p = Math.max(0, Math.min(1, x)) * (n - 1), a = Math.floor(p), b = Math.min(n - 1, a + 1);
        const t = (1 - Math.cos((p - a) * Math.PI)) / 2;
        const v = bands[a] + (bands[b] - bands[a]) * t;
        const pos = x * 2 - 1;
        return Math.min(1, v * 1.9) * Math.exp(-pos * pos / 0.4);
    }

    // closed lobes wherever the shape is at least 1.5px thick: the top edge left to right, then the mirrored
    // bottom edge back. Thinner stretches are left out, so no thin line runs through the labels
    function lobes(offset, scale) {
        const mid = height / 2, out = [];
        let top = [], bottom = [];
        const close = () => {
            if (top.length > 1)
                out.push(top.concat(bottom, [top[0]]));
            top = [];
            bottom = [];
        };
        for (let i = 0; i <= samples; i++) {
            const x = i / samples * width, a = amp(i / samples + offset) * mid * scale;
            if (a < 1.5) {
                close();
                continue;
            }
            if (top.length === 0) {
                top.push(Qt.point(x, mid));
                bottom.unshift(Qt.point(x, mid));
            }
            top.push(Qt.point(x, mid - a));
            bottom.unshift(Qt.point(x, mid + a));
        }
        close();
        return out;
    }

    readonly property var outer: lobes(0, 1)
    readonly property var inner: lobes(jolt, 0.6)

    onEnergyChanged: {
        if (Config.style.glitch && energy > 0.6 && energy - lastEnergy > 0.12) {
            jolt = (Math.random() < 0.5 ? -1 : 1) * 0.04;
            settle.restart();
        }
        lastEnergy = energy;
    }

    Timer {
        id: settle
        interval: 110
        onTriggered: root.jolt = 0
    }

    Shape {
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer
        layer.enabled: true
        layer.effect: MultiEffect {
            shadowEnabled: true
            shadowColor: Theme.glitch
            shadowOpacity: 0.5
            shadowBlur: 0.6
            shadowHorizontalOffset: 0
            shadowVerticalOffset: 0
            blurMax: 12
        }

        // the faint outer layer, strongest along the middle
        ShapePath {
            strokeColor: "transparent"
            fillGradient: LinearGradient {
                x1: 0
                y1: 0
                x2: 0
                y2: root.height
                GradientStop { position: 0; color: "transparent" }
                GradientStop { position: 0.5; color: Qt.alpha(Theme.glitch, 0.4) }
                GradientStop { position: 1; color: "transparent" }
            }
            PathMultiline { paths: root.outer }
        }

        // the inner layer: coral at the sides, a hot amber core in the middle, cyan for a moment on a beat
        ShapePath {
            strokeColor: "transparent"
            fillGradient: LinearGradient {
                x1: 0
                y1: 0
                x2: root.width
                y2: 0
                GradientStop { position: 0.15; color: Qt.alpha(root.jolt !== 0 ? Theme.accent : Theme.glitch, 0.8) }
                GradientStop { position: 0.5; color: Qt.alpha(root.jolt !== 0 ? Theme.accent : Theme.warn, 0.9) }
                GradientStop { position: 0.85; color: Qt.alpha(root.jolt !== 0 ? Theme.accent : Theme.glitch, 0.8) }
            }
            PathMultiline { paths: root.inner }
        }
    }

    // scanlines cut through the shape, every third row, like the panel tear
    Repeater {
        model: Math.floor(root.height / 3)

        Rectangle {
            required property int index
            y: index * 3 + 1
            width: root.width
            height: 1
            color: Qt.alpha(Theme.bg, 0.55)
        }
    }
}
