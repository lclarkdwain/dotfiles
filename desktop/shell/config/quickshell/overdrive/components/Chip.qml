// Status tag: tone neutral, on, warn or alert; outlined, or filled for states that need attention.
// pulse breathes it, for something live such as a recording.
import QtQuick
import qs.theme

Item {
    id: root

    property string text: ""
    property string icon: ""
    property string tone: "neutral"
    property bool filled: false
    property bool pulse: false
    property color sign: Theme.accent

    readonly property color tint: ({ neutral: Theme.muted, on: sign, warn: Theme.warn, alert: Theme.alert })[tone] ?? Theme.muted
    readonly property color ink: filled ? Theme.crust : tint

    implicitWidth: row.implicitWidth + 2 * Tokens.s4
    implicitHeight: Tokens.small + 2 * Tokens.s2 + 2

    Chamfer {
        anchors.fill: parent
        topRight: Tokens.cutSmall
        fill: root.filled ? root.tint : "transparent"
        stroke: root.tone === "neutral" ? Theme.line : root.tint
    }

    Neon {
        anchors.fill: parent
        lit: root.tone !== "neutral" && !root.filled
        color: root.tint
        dimmed: 1
        glow: 0.5

        Row {
            id: row
            anchors.centerIn: parent
            spacing: Tokens.s2

            Text {
                visible: root.icon !== ""
                text: root.icon
                color: root.ink
                font.family: Theme.icon
                font.pixelSize: Tokens.small
                anchors.verticalCenter: parent.verticalCenter
            }

            Txt {
                visible: root.text !== ""
                role: "caption"
                textFormat: Text.PlainText
                text: root.text
                color: root.ink
                anchors.verticalCenter: parent.verticalCenter
            }
        }
    }

    SequentialAnimation on opacity {
        running: root.pulse && Tokens.motion > 0
        loops: Animation.Infinite
        onRunningChanged: if (!running) root.opacity = 1
        NumberAnimation { to: 0.45; duration: Tokens.pulse; easing.type: Easing.InOutSine }
        NumberAnimation { to: 1; duration: Tokens.pulse; easing.type: Easing.InOutSine }
    }
}
