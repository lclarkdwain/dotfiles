// One pinned app over the launcher's line: its Ctrl number, icon and name, brighter while it has windows open
import QtQuick
import qs.components
import qs.theme

Item {
    id: root

    required property int number
    required property var entry
    property bool running: false
    // the number sits above the icon instead of beside it
    readonly property bool narrow: width < Tokens.px(160)

    signal run
    signal unpin

    KeyHint {
        x: Tokens.px(12)
        y: Tokens.px(8)
        held: "Ctrl+"
        key: root.number
        size: Tokens.px(13)
    }
    AppIcon {
        anchors.horizontalCenter: parent.horizontalCenter
        y: Tokens.px(root.narrow ? 28 : 10)
        size: Tokens.px(root.narrow ? 46 : 58)
        scale: area.containsMouse ? 1.1 : 1
        appId: root.entry.id
    }
    Txt {
        anchors.horizontalCenter: parent.horizontalCenter
        y: Tokens.px(84)
        width: Math.min(implicitWidth, parent.width - Tokens.px(12))
        text: root.entry.name
        color: area.containsMouse ? Theme.accent : root.running ? Theme.bright : Theme.fg
        font.pixelSize: Tokens.px(16)
        font.bold: true
    }
    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        acceptedButtons: Qt.LeftButton | Qt.RightButton
        cursorShape: Qt.PointingHandCursor
        onClicked: m => m.button === Qt.RightButton ? root.unpin() : root.run()
    }
}
