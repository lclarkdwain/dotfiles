// A sub-panel inside Today: a chamfered plate with its title on a hairline.
// Sized by its content unless given a height.
import QtQuick
import qs.components
import qs.theme

Item {
    id: root

    default property alias content: body.data
    property string title: ""
    property alias headerRight: right.data
    property color sign: Theme.accent
    property real pad: Tokens.s5

    implicitHeight: Tokens.px(30) + body.childrenRect.height + pad

    Chamfer {
        anchors.fill: parent
        topRight: Tokens.px(14)
        bottomLeft: Tokens.px(8)
        // a dark backing under the tint, so text reads over a see-through panel
        fill: Qt.tint(Qt.alpha(Theme.bg, 0.45), Qt.alpha(root.sign, 0.05))
        stroke: Qt.alpha(root.sign, 0.35)
    }

    Txt {
        id: titleText
        x: Tokens.s4
        y: (Tokens.px(18) - height) / 2
        role: "label"
        text: root.title
        color: root.sign
    }
    Rectangle {
        anchors.left: titleText.right
        anchors.leftMargin: Tokens.s4
        anchors.right: right.left
        anchors.rightMargin: Tokens.s4
        anchors.verticalCenter: titleText.verticalCenter
        height: 1
        color: Qt.alpha(root.sign, 0.25)
    }
    Row {
        id: right
        anchors.right: parent.right
        anchors.rightMargin: Tokens.px(18)
        anchors.verticalCenter: titleText.verticalCenter
        spacing: Tokens.s3
    }

    Item {
        id: body
        x: root.pad
        y: Tokens.px(30)
        width: root.width - 2 * root.pad
    }
}
