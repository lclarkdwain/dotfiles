// One section of a Settings page, marked out like a blueprint: a rule across the top and a margin line down
// the left that cross and run past each other, a tick through the rule's far end, a foot under the margin.
// No box: the lines separate sections without enclosing them.
import QtQuick
import qs.components
import qs.theme

Item {
    id: root

    default property alias rows: column.data
    property alias spacing: column.spacing
    property string title: ""
    property alias headerRight: right.data
    property color sign: Theme.accent
    // how far the lines run past where they meet
    readonly property real over: Tokens.s4
    // room above the rule for the margin line's overshoot, so stacked sections need no spacing of their own
    readonly property real gap: over + Tokens.s4
    readonly property color lineColor: Qt.alpha(sign, 0.3)
    readonly property color markColor: Qt.alpha(sign, 0.75)

    width: parent ? parent.width : 0
    implicitHeight: column.y + column.implicitHeight + Tokens.s5

    Item {
        id: lines
        y: root.gap
        width: root.width
        height: root.height - root.gap

        // top rule, from before the margin line to past the right edge
        Rectangle { x: -root.over; y: 0; width: root.width + 2 * root.over; height: 1; color: root.lineColor }
        // margin line, from above the rule to the bottom
        Rectangle { x: 0; y: -root.over; width: 1; height: lines.height + root.over; color: root.lineColor }
        // the crossing, brighter
        Rectangle { x: -Tokens.s2; y: 0; width: 2 * Tokens.s2 + 1; height: 1; color: root.markColor }
        Rectangle { x: 0; y: -Tokens.s2; width: 1; height: 2 * Tokens.s2 + 1; color: root.markColor }
        // tick through the rule's far end
        Rectangle { x: root.width; y: -Tokens.s2; width: 1; height: 2 * Tokens.s2 + 1; color: root.markColor }
        // foot under the margin line
        Rectangle { x: -Tokens.s2; y: lines.height - 1; width: 2 * Tokens.s3; height: 1; color: root.lineColor }
    }

    Txt {
        id: titleText
        x: Tokens.s5
        y: root.gap + Tokens.s3
        role: "label"
        text: root.title
        color: root.sign
    }
    Row {
        id: right
        anchors.right: parent.right
        anchors.verticalCenter: titleText.verticalCenter
        spacing: Tokens.s3
    }

    Column {
        id: column
        x: Tokens.s5
        y: titleText.y + titleText.height + Tokens.s4
        width: root.width - x
        spacing: 10
    }
}
