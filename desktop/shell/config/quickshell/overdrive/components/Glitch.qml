// Holds panel content and tears it in when shown and out when hidden, using shaders/glitch.frag
import QtQuick
import qs.services
import qs.theme

Item {
    id: root

    default property alias content: holder.data
    property bool shown: false
    // holds the tear at progress, for stills; nothing animates
    property bool frozen: false
    // tear in only once frames arrive: a big window's first ones are late, and would skip most of it
    property bool late: false
    // true from the moment shown turns on until the closing tear has finished
    readonly property bool present: shown || anim.running || frozen
    // 0 settled on screen, 1 fully torn away
    property real progress: 1

    Component.onCompleted: if (!frozen)
        progress = shown ? 0 : 1

    // jumps to fully shown or gone without a tear, for a caller that replays its own opening
    function snap(on: bool): void {
        anim.stop();
        firstFrames.stop();
        progress = on ? 0 : 1;
    }

    onShownChanged: {
        anim.stop();
        fx.seed = Math.random() * 100;
        anim.from = progress;
        anim.to = shown ? 0 : 1;
        anim.duration = Config.style.glitch ? (shown ? 280 : 180) : 0;
        anim.easing.type = shown ? Easing.OutCubic : Easing.InCubic;
        firstFrames.stop();
        if (late && shown && anim.duration > 0) {
            firstFrames.reset();
            firstFrames.start();
        } else {
            anim.start();
        }
    }

    FrameAnimation {
        id: firstFrames
        onTriggered: if (currentFrame >= 2) {
            stop();
            anim.start();
        }
    }

    NumberAnimation {
        id: anim
        target: root
        property: "progress"
    }

    Item {
        id: holder
        anchors.fill: parent
        visible: root.present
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
        property real dir: root.shown ? 1 : -1
        property size px: Qt.size(width, height)
        property color tintA: Theme.accent
        property color tintB: Theme.glitch

        anchors.fill: parent
        visible: (anim.running && anim.duration > 0) || firstFrames.running || (root.frozen && root.progress > 0)
        fragmentShader: Qt.resolvedUrl("shaders/glitch.frag.qsb")
    }
}
