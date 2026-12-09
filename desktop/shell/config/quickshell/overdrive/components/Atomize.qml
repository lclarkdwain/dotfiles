// Holds round content and breaks it down into atoms as progress runs 0..1, using shaders/atomize.frag; the
// effect reaches past the content by `reach` of its size, for the atoms' drift
import QtQuick
import qs.theme

Item {
    id: root

    default property alias content: holder.data
    property real progress: 0
    property color tint: Theme.accent
    property real reach: 0.35

    readonly property real m: Math.max(width, height) * reach

    Item {
        id: holder
        anchors.fill: parent
        visible: root.progress < 1
    }

    ShaderEffectSource {
        id: source
        sourceItem: holder
        sourceRect: Qt.rect(-root.m, -root.m, root.width + 2 * root.m, root.height + 2 * root.m)
        hideSource: fx.visible
        live: fx.visible
        visible: false
    }

    ShaderEffect {
        id: fx

        property var source: source
        property real progress: root.progress
        property real seed: 17
        property size px: Qt.size(width, height)
        property color tint: root.tint

        x: -root.m
        y: -root.m
        width: root.width + 2 * root.m
        height: root.height + 2 * root.m
        visible: root.progress > 0 && root.progress < 1
        fragmentShader: Qt.resolvedUrl("shaders/atomize.frag.qsb")
    }
}
