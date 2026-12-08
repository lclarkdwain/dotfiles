// A tag: what a leader line points at. A see-through plate with a faint hairline and bright corner
// brackets, and an optional kicker caption over or under it. Lit (hovered or picked) fills it a little more.
import QtQuick
import qs.theme

Item {
    id: root

    default property alias content: row.data
    property color sign: Theme.accent
    property bool lit: false
    // a small caption over the plate, e.g. the place a time belongs to
    property string kicker: ""
    property bool kickerBelow: false
    // the kicker lines up with this side of the plate: the side the leader does not come from
    property bool kickerRight: false
    readonly property real plateTop: kickerText.visible && !kickerBelow ? kickerText.height + Tokens.s1 : 0
    readonly property real plateHeight: Tokens.px(22)
    // the plate's vertical middle, where a leader should join
    readonly property real joinY: plateTop + plateHeight / 2

    implicitWidth: Math.max(row.implicitWidth + 2 * Tokens.s4, kickerText.visible ? kickerText.implicitWidth : 0)
    implicitHeight: plateHeight + (kickerText.visible ? kickerText.height + Tokens.s1 : 0)

    Txt {
        id: kickerText
        visible: root.kicker !== ""
        x: root.kickerRight ? root.width - width : 0
        y: root.kickerBelow ? root.plateHeight + Tokens.s1 : 0
        role: "caption"
        font.pixelSize: Tokens.px(10)
        color: Qt.alpha(root.sign, 0.85)
        text: root.kicker
    }

    Item {
        id: plate
        y: root.plateTop
        width: root.width
        height: root.plateHeight

        // dark enough behind the tint to read over whatever it floats on
        Rectangle {
            anchors.fill: parent
            color: Qt.alpha(Theme.bg, 0.55)
        }
        Rectangle {
            anchors.fill: parent
            color: Qt.alpha(root.sign, root.lit ? 0.26 : 0.1)
            border.color: Qt.alpha(root.sign, 0.3)
            border.width: 1
        }
        // corner brackets
        Repeater {
            model: 4
            Item {
                required property int index
                readonly property bool r: index % 2 === 1
                readonly property bool b: index > 1
                x: r ? plate.width - 6 : 0
                y: b ? plate.height - 6 : 0
                width: 6
                height: 6
                Rectangle { y: parent.b ? 5 : 0; width: 6; height: 1; color: root.sign }
                Rectangle { x: parent.r ? 5 : 0; width: 1; height: 6; color: root.sign }
            }
        }
        Row {
            id: row
            anchors.centerIn: parent
            spacing: Tokens.s3
        }
    }
}
