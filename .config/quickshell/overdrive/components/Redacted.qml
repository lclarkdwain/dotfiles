// [REDACTED] bar over its parent Text or TextInput while Redact is active
import QtQuick
import qs.services
import qs.theme

Rectangle {
    id: root

    readonly property Item target: parent
    // extra condition, for text that is only sometimes sensitive
    property bool when: true
    // widen the parent to fit the bar
    property bool grow: false

    visible: Redact.active && when && target.text !== ""
    x: target.horizontalAlignment === Text.AlignRight ? target.width - width : target.horizontalAlignment === Text.AlignHCenter ? (target.width - width) / 2 : 0
    y: target.verticalAlignment === Text.AlignVCenter ? (target.height - height) / 2 : target.verticalAlignment === Text.AlignBottom ? target.height - height : 0
    width: Math.max(target.contentWidth, label.implicitWidth + 12)
    height: Math.max(target.contentHeight, label.implicitHeight + 2)
    color: Theme.crust
    border.color: Theme.line

    // hide the parent's own text too
    Binding {
        target: root.target
        property: "color"
        value: "transparent"
        when: root.visible
    }

    // bar width while shown, content width otherwise
    Binding {
        target: root.target
        property: "width"
        value: root.visible ? root.width : root.target.implicitWidth
        when: root.grow
    }

    Hatch {
        anchors.fill: parent
        anchors.margins: 1
        stripe: Qt.alpha(Theme.muted, 0.2)
        gap: 5
    }

    Text {
        id: label
        x: 6
        anchors.verticalCenter: parent.verticalCenter
        text: "[REDACTED]"
        color: Theme.muted
        font.family: Theme.mono
        font.pixelSize: Math.max(9, Math.min(root.target.font.pixelSize - 1, 12))
        font.letterSpacing: 1
    }
}
