// Holds content and lets an electric burst run over it on demand (shaders/zap.frag): zap(from, to) with
// the part that changed, as fractions of the width. Leave room above and below for the slivers to jump.
import QtQuick
import qs.services
import qs.theme

Item {
    id: root

    default property alias content: holder.data
    // 0..1 while a burst runs; for stills, set frozen and hold it here
    property real progress: 0
    property bool frozen: false
    property real from: 0
    property real to: 1
    // sideways like the OD// mark (the chosen look); false tears up and down
    property bool horizontal: true

    function zap(a: real, b: real): void {
        if (!Config.style.glitch)
            return;
        from = Math.min(a, b);
        to = Math.max(a, b);
        fx.seed = Math.random() * 100;
        burst.restart();
    }

    NumberAnimation {
        id: burst
        target: root
        property: "progress"
        from: 0.001
        to: 1
        duration: 260
        onFinished: root.progress = 0
    }

    Item {
        id: holder
        anchors.fill: parent
    }

    ShaderEffectSource {
        id: source
        sourceItem: holder
        hideSource: fx.visible
        live: fx.visible
        visible: false
    }

    ShaderEffect {
        id: fx

        property var source: source
        property real progress: root.progress
        property real seed: 0
        property size px: Qt.size(width, height)
        property point band: Qt.point(root.from, root.to)
        property real across: root.horizontal ? 1 : 0
        property color tintA: Theme.accent
        property color tintB: Theme.glitch

        anchors.fill: parent
        visible: root.progress > 0 && root.progress < 1 && (burst.running || root.frozen)
        fragmentShader: Qt.resolvedUrl("shaders/zap.frag.qsb")
    }
}
