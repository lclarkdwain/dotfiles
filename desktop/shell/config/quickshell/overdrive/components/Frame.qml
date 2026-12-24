// Panel with a circuit-trace outline (HudFrame) and a title row, for drop-downs and popups
import QtQuick
import qs.theme

Item {
    id: root

    default property alias content: body.data
    property alias headerRight: header.data
    // something small sitting in the triangle outside the top-right cut, such as a close button
    property alias corner: cornerSlot.data
    property string title: ""
    property string subtitle: ""
    property color sign: Theme.accent
    // size of the top-right cut, which can hold the corner item
    property real cornerCut: 16
    // how far the container's own corner lies beyond the frame, so the corner item centres on what shows
    property real cornerOutset: 0

    HudFrame {
        anchors.fill: parent
        cutTop: root.cornerCut
        sign: root.sign
        fill: Theme.bg
    }

    // centred on the circle inside the visible corner: the cut line out to the container's edges
    Item {
        id: cornerSlot
        readonly property real leg: Math.min(root.cornerCut, root.width / 3, root.height / 3) + 2 * root.cornerOutset
        x: root.width + root.cornerOutset - leg * 0.293 - width / 2
        y: leg * 0.293 - root.cornerOutset - height / 2
        width: 16
        height: 16
    }

    Row {
        x: 16
        y: 14
        spacing: 10

        Text {
            id: titleText
            // long titles, such as an app's menu heading, stop short of the subtitle and the header items
            width: Math.min(implicitWidth, root.width - 40 - header.width - (subtitleText.visible ? subtitleText.implicitWidth + 10 : 0))
            elide: Text.ElideRight
            textFormat: Text.PlainText
            text: root.title
            color: Theme.head
            font.family: Theme.text
            font.pixelSize: 18
            font.bold: true
            font.letterSpacing: 2
        }

        Text {
            id: subtitleText
            visible: root.subtitle !== ""
            textFormat: Text.PlainText
            text: "// " + root.subtitle
            color: Theme.glitch
            font.family: Theme.mono
            font.pixelSize: 12
            font.letterSpacing: 1
            anchors.baseline: titleText.baseline
        }
    }

    Row {
        id: header
        anchors.right: parent.right
        anchors.rightMargin: 22
        anchors.top: parent.top
        anchors.topMargin: 14
        spacing: 8
    }

    Item {
        id: body
        anchors.fill: parent
        anchors.topMargin: 50
        anchors.leftMargin: 16
        anchors.rightMargin: 16
        anchors.bottomMargin: 14
    }
}
