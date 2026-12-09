// A sub-panel inside Today and the system monitor: the HUD's drafting frame, see-through, with its title in
// the header and anything given as headerRight at the header's right. Sized by its content unless given a
// height. Its frame lines run Draft's `over` past the edges: keep at least that much between panels.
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

    implicitHeight: body.y + body.childrenRect.height + pad

    Draft {
        id: frame
        anchors.fill: parent
        title: root.title
        sign: root.sign
        fill: 0.45
        still: true
        pad: root.pad
    }

    Row {
        id: right
        anchors.right: parent.right
        anchors.rightMargin: root.pad
        y: (frame.head - height) / 2
        spacing: Tokens.s3
    }

    Item {
        id: body
        x: frame.margin + root.pad
        y: frame.head + Tokens.s2
        width: root.width - x - root.pad
    }
}
