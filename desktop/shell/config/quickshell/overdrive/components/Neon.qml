// Lights its content like a neon sign: dimmed when off, flickers on when lit, then holds with a glow;
// buzz keeps it stuttering, like a failing tube.
import QtQuick
import QtQuick.Effects
import qs.services

Item {
    id: root

    default property alias content: holder.data
    property bool lit: false
    property bool buzz: false
    property color color: "white"
    // halo strength while lit, 0..1
    property real glow: 0.8
    // content opacity while off
    property real dimmed: 0.55
    // 1 when steady; dips while flickering
    property real flicker: 1

    function settle() {
        flickerAnim.stop();
        buzzAnim.stop();
        flicker = 1;
    }

    onLitChanged: {
        settle();
        if (lit && Config.style.glitch)
            flickerAnim.start();
    }
    onBuzzChanged: {
        settle();
        if (buzz && Config.style.glitch)
            buzzAnim.start();
    }

    SequentialAnimation {
        id: flickerAnim
        PropertyAction { target: root; property: "flicker"; value: 0 }
        PauseAnimation { duration: 40 }
        PropertyAction { target: root; property: "flicker"; value: 1 }
        PauseAnimation { duration: 50 }
        PropertyAction { target: root; property: "flicker"; value: 0.05 }
        PauseAnimation { duration: 70 }
        PropertyAction { target: root; property: "flicker"; value: 0.9 }
        PauseAnimation { duration: 40 }
        PropertyAction { target: root; property: "flicker"; value: 0.25 }
        PauseAnimation { duration: 50 }
        PropertyAction { target: root; property: "flicker"; value: 1 }
        PauseAnimation { duration: 110 }
        PropertyAction { target: root; property: "flicker"; value: 0.45 }
        PauseAnimation { duration: 40 }
        PropertyAction { target: root; property: "flicker"; value: 1 }
    }

    SequentialAnimation {
        id: buzzAnim
        loops: Animation.Infinite
        PauseAnimation { duration: 520 }
        PropertyAction { target: root; property: "flicker"; value: 0.35 }
        PauseAnimation { duration: 45 }
        PropertyAction { target: root; property: "flicker"; value: 1 }
        PauseAnimation { duration: 70 }
        PropertyAction { target: root; property: "flicker"; value: 0.6 }
        PauseAnimation { duration: 35 }
        PropertyAction { target: root; property: "flicker"; value: 1 }
        PauseAnimation { duration: 260 }
    }

    Item {
        id: holder
        anchors.fill: parent
        opacity: root.lit || root.buzz ? 0.3 + 0.7 * root.flicker : root.dimmed
        layer.enabled: (root.lit || root.buzz) && root.glow > 0
        layer.effect: MultiEffect {
            shadowEnabled: true
            shadowColor: root.color
            shadowOpacity: root.glow
            shadowBlur: 0.8
            shadowHorizontalOffset: 0
            shadowVerticalOffset: 0
            blurMax: 20
        }
    }
}
