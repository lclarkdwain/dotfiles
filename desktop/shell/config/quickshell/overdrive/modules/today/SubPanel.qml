// A sub-panel inside Today: a chamfered plate with a solid block and its title on a hairline.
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
        fill: Qt.alpha(root.sign, 0.035)
        stroke: Qt.alpha(root.sign, 0.35)
    }

    Rectangle {
        id: tab
        x: 0
        y: 0
        width: Tokens.px(6)
        height: Tokens.px(18)
        color: root.sign
    }
    Txt {
        id: titleText
        anchors.left: tab.right
        anchors.leftMargin: Tokens.s3
        anchors.verticalCenter: tab.verticalCenter
        role: "label"
        text: root.title
        color: root.sign
    }
    Rectangle {
        anchors.left: titleText.right
        anchors.leftMargin: Tokens.s4
        anchors.right: right.left
        anchors.rightMargin: Tokens.s4
        anchors.verticalCenter: tab.verticalCenter
        height: 1
        color: Qt.alpha(root.sign, 0.25)
    }
    Row {
        id: right
        anchors.right: parent.right
        anchors.rightMargin: Tokens.px(18)
        anchors.verticalCenter: tab.verticalCenter
        spacing: Tokens.s3
    }

    Item {
        id: body
        x: root.pad
        y: Tokens.px(30)
        width: root.width - 2 * root.pad
    }
}
