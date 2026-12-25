// One cell of the pinned strip: its Ctrl number, icon, name and open windows; empty without an entry
import QtQuick
import qs.components
import qs.theme

Item {
    id: root

    required property int number
    property var entry: null
    property int windows: 0

    signal run
    signal unpin

    Rectangle {
        visible: area.containsMouse
        anchors.fill: parent
        anchors.margins: 1
        color: Qt.alpha(Theme.accent, 0.1)
    }
    Txt {
        x: Tokens.s3
        y: Tokens.s2
        role: "caption"
        text: "CTRL+" + root.number
        color: root.entry ? Theme.accent : Theme.dim
    }
    OpenCount {
        anchors.right: parent.right
        anchors.rightMargin: Tokens.s3
        y: Tokens.s3
        brief: true
        count: root.windows
    }
    AppIcon {
        visible: root.entry !== null
        anchors.horizontalCenter: parent.horizontalCenter
        y: Tokens.px(20)
        size: Tokens.px(32)
        appId: root.entry ? root.entry.id : ""
    }
    Txt {
        x: Tokens.s2
        width: parent.width - 2 * Tokens.s2
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Tokens.s3
        horizontalAlignment: Text.AlignHCenter
        text: root.entry ? root.entry.name : ""
        color: area.containsMouse ? Theme.bright : Theme.fg
        font.pixelSize: Tokens.small
        font.bold: true
    }
    MouseArea {
        id: area
        anchors.fill: parent
        enabled: root.entry !== null
        hoverEnabled: true
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        cursorShape: Qt.PointingHandCursor
        onClicked: m => m.button === Qt.RightButton ? root.unpin() : root.run()
    }
}
