// A launcher item's picture: the app's icon, or the glyph of a command, emoji, sum or clipboard entry
import QtQuick
import qs.components
import qs.theme

Item {
    id: root

    property var it: null
    property int size: 24
    property color color: Theme.fg
    readonly property string kind: it ? it.kind : ""

    width: size
    height: size

    AppIcon {
        visible: root.kind === "app"
        size: root.size
        appId: root.kind === "app" ? root.it.entry.id : ""
    }
    Text {
        visible: root.kind !== "app"
        anchors.centerIn: parent
        // some entries are several characters long
        scale: Math.min(1, root.size * 1.2 / Math.max(1, implicitWidth))
        textFormat: Text.PlainText
        text: root.kind === "emoji" ? root.it.char : root.kind === "cmd" ? root.it.cmd.glyph : root.kind === "clip" ? (root.it.image ? "\u{f02e9}" : "\u{f014c}") : root.kind === "fetch" ? "\u{f0b9a}" : root.kind === "project" ? (root.it.project.of ? "\u{f062c}" : "\u{f02a2}") : root.kind === "calc" ? "=" : ""
        color: root.color
        font.family: Theme.icon
        font.pixelSize: root.size * 0.85
    }
}
