// The music as a waveform round a circle's rim: radial ticks reaching out from `inner` by up to `reach`,
// mirrored so the bass sits at the sides. Drawn by shaders/rimwave.frag: only the 28 levels cross each frame.
import QtQuick
import qs.services
import qs.theme

Item {
    id: root

    property real inner: width * 0.4
    property real reach: width * 0.06
    property int ticks: 180
    property color tone: Theme.accent

    // Media.levels as 0..1, padded to 28 bands
    readonly property var lv: {
        const l = Media.levels.map(v => Math.max(0, Math.min(100, v)) / 100);
        while (l.length < 28)
            l.push(0);
        return l;
    }

    ShaderEffect {
        anchors.fill: parent
        property size px: Qt.size(width, height)
        property real inner: root.inner
        property real reach: root.reach
        property real ticks: root.ticks
        property vector4d lv0: Qt.vector4d(root.lv[0], root.lv[1], root.lv[2], root.lv[3])
        property vector4d lv1: Qt.vector4d(root.lv[4], root.lv[5], root.lv[6], root.lv[7])
        property vector4d lv2: Qt.vector4d(root.lv[8], root.lv[9], root.lv[10], root.lv[11])
        property vector4d lv3: Qt.vector4d(root.lv[12], root.lv[13], root.lv[14], root.lv[15])
        property vector4d lv4: Qt.vector4d(root.lv[16], root.lv[17], root.lv[18], root.lv[19])
        property vector4d lv5: Qt.vector4d(root.lv[20], root.lv[21], root.lv[22], root.lv[23])
        property vector4d lv6: Qt.vector4d(root.lv[24], root.lv[25], root.lv[26], root.lv[27])
        property color tone: root.tone
        property color peak: Theme.glitch
        fragmentShader: Qt.resolvedUrl("shaders/rimwave.frag.qsb")
    }
}
