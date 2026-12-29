// One of an account's Claude limits: how much is used, and a mark for how much of its time has passed
import QtQuick
import qs.components
import qs.theme

Row {
    id: root

    property string label: ""
    property real labelWidth: Tokens.px(62)
    property real barWidth: Tokens.px(120)
    // one of Agents.limits().windows; none was seen when missing
    property var how: null
    property bool resets: true
    readonly property bool known: how?.known === true
    readonly property color tone: !known ? Theme.muted : how.high ? Theme.warn : Theme.fg

    spacing: Tokens.s4
    opacity: known && how.old ? 0.55 : 1

    Txt { width: root.labelWidth; anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.label }
    Meter {
        width: root.barWidth
        height: Tokens.px(8)
        anchors.verticalCenter: parent.verticalCenter
        count: 20
        stretch: true
        value: root.known ? root.how.used : 0
        hot: root.known && root.how.high

        Rectangle {
            visible: root.known
            x: Math.round((parent.width - 1) * (root.how?.passed ?? 0))
            y: -Tokens.s2
            width: 1
            height: parent.height + 2 * Tokens.s2
            color: Theme.bright
        }
    }
    Txt { width: Tokens.px(34); anchors.verticalCenter: parent.verticalCenter; horizontalAlignment: Text.AlignRight; role: "caption"; color: root.tone; text: root.known ? root.how.used + "%" : "–" }
    Txt { visible: root.resets; width: Tokens.px(130); anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.how?.resets ?? "NOT SEEN YET" }
}
