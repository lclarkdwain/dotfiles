// The bar's glitch visualiser wrapped round a circle: coral shades round an amber core, radial scanlines,
// a cyan swell on beats. Mirrored both ways: the bass sits at the sides, the treble top and bottom, so it
// stays balanced and a label low in the middle stays readable. Drawn by shaders/radial.frag: only the 28
// levels cross over each frame.
import QtQuick
import qs.services
import qs.theme

Item {
    id: root

    // the waveform starts at `base` from the centre and reaches up to `reach` further out
    property real base: width * 0.12
    property real reach: width * 0.36
    // Media.levels as 0..1, padded to the 28 bands the shader reads
    readonly property var lv: {
        const l = Media.levels.map(v => Math.max(0, Math.min(100, v)) / 100);
        while (l.length < 28)
            l.push(0);
        return l;
    }
    readonly property real energy: Media.levels.length ? Media.levels.slice(0, 8).reduce((a, b) => a + b, 0) / 800 : 0
    property real lastEnergy: 0
    // swell of the inner layer; jumps on a beat, then settles
    property real jolt: 0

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

    ShaderEffect {
        anchors.fill: parent
        fragmentShader: Qt.resolvedUrl("shaders/radial.frag.qsb")

        property size px: Qt.size(width, height)
        property real base: root.base
        property real reach: root.reach
        property real jolt: root.jolt
        property vector4d lv0: Qt.vector4d(root.lv[0], root.lv[1], root.lv[2], root.lv[3])
        property vector4d lv1: Qt.vector4d(root.lv[4], root.lv[5], root.lv[6], root.lv[7])
        property vector4d lv2: Qt.vector4d(root.lv[8], root.lv[9], root.lv[10], root.lv[11])
        property vector4d lv3: Qt.vector4d(root.lv[12], root.lv[13], root.lv[14], root.lv[15])
        property vector4d lv4: Qt.vector4d(root.lv[16], root.lv[17], root.lv[18], root.lv[19])
        property vector4d lv5: Qt.vector4d(root.lv[20], root.lv[21], root.lv[22], root.lv[23])
        property vector4d lv6: Qt.vector4d(root.lv[24], root.lv[25], root.lv[26], root.lv[27])
        property color glitch: Theme.glitch
        property color warn: Theme.warn
        property color accent: Theme.accent
        property color bg: Theme.bg
    }
}
