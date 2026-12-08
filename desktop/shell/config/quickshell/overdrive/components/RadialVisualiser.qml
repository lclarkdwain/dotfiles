// The bar's glitch visualiser wrapped round a circle: coral shades round an amber core, radial scanlines,
// a cyan swell on beats. Mirrored both ways: the bass sits at the sides, the treble top and bottom, so it
// stays balanced and a label low in the middle stays readable.
import QtQuick
import QtQuick.Effects
import QtQuick.Shapes
import qs.services
import qs.theme

Item {
    id: root

    // the waveform starts at `base` from the centre and reaches up to `reach` further out
    property real base: width * 0.12
    property real reach: width * 0.36
    property int samples: 120
    readonly property real cx: width / 2
    readonly property real cy: height / 2
    // Media.levels mirrored, so the bass sits in the middle of each half's sweep, at the sides
    readonly property var bands: {
        const l = Media.levels.map(v => Math.max(0, Math.min(100, v)) / 100);
        return l.slice().reverse().concat(l);
    }
    readonly property real energy: Media.levels.length ? Media.levels.slice(0, 8).reduce((a, b) => a + b, 0) / 800 : 0
    property real lastEnergy: 0
    // swell of the inner layer; jumps on a beat, then settles
    property real jolt: 0

    // smooth level at x (0..1 round the circle); each half of the circle sweeps the mirrored bands
    function amp(x) {
        const n = bands.length;
        if (n === 0)
            return 0;
        const h = x < 0.5 ? x * 2 : (1 - x) * 2;
        const p = Math.max(0, Math.min(1, h)) * (n - 1), a = Math.floor(p), b = Math.min(n - 1, a + 1);
        const t = (1 - Math.cos((p - a) * Math.PI)) / 2;
        return Math.min(1, (bands[a] + (bands[b] - bands[a]) * t) * 1.9);
    }

    // the closed outline: x runs from the bottom, up one side to the top and down the other
    function outline(scale) {
        const pts = [];
        for (let i = 0; i <= samples; i++) {
            const x = i / samples;
            const ang = (90 + x * 360) * Math.PI / 180;
            const rad = base + amp(x) * reach * scale;
            pts.push(Qt.point(cx + Math.cos(ang) * rad, cy + Math.sin(ang) * rad));
        }
        return pts;
    }

    readonly property var outer: outline(1)
    readonly property var inner: outline(0.6 + jolt)

    onEnergyChanged: {
        if (Config.style.glitch && energy > 0.6 && energy - lastEnergy > 0.12) {
            jolt = 0.25;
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

        ShapePath {
            strokeColor: "transparent"
            fillGradient: RadialGradient {
                centerX: root.cx
                centerY: root.cy
                centerRadius: root.base + root.reach
                focalX: root.cx
                focalY: root.cy
                GradientStop { position: 0; color: "transparent" }
                GradientStop { position: root.base / (root.base + root.reach) + 0.05; color: Qt.alpha(Theme.glitch, 0.45) }
                GradientStop { position: 1; color: "transparent" }
            }
            PathPolyline { path: root.outer }
        }

        ShapePath {
            strokeColor: "transparent"
            fillGradient: RadialGradient {
                centerX: root.cx
                centerY: root.cy
                centerRadius: root.base + root.reach * 0.6
                focalX: root.cx
                focalY: root.cy
                GradientStop { position: 0; color: Qt.alpha(root.jolt !== 0 ? Theme.accent : Theme.warn, 0.9) }
                GradientStop { position: 1; color: Qt.alpha(root.jolt !== 0 ? Theme.accent : Theme.glitch, 0.8) }
            }
            PathPolyline { path: root.inner }
        }
    }

    // scanlines, as rings
    Repeater {
        model: Math.floor(root.reach / 3)
        Rectangle {
            required property int index
            readonly property real rad: root.base + index * 3 + 1
            x: root.cx - rad
            y: root.cy - rad
            width: rad * 2
            height: rad * 2
            radius: rad
            color: "transparent"
            border.color: Qt.alpha(Theme.bg, 0.55)
            border.width: 1
        }
    }
}
