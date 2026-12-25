// A key and what it does: "Enter open"; keys given with a number read "Ctrl+1", the number lit
import QtQuick
import qs.components
import qs.theme

Row {
    id: root

    property string key: ""
    property string does: ""
    // "Ctrl+" before a number that is the part to look for
    property string held: ""
    property int size: Tokens.px(15)
    property color tint: Theme.accent
    property color color: Theme.muted

    spacing: Tokens.px(7)

    Row {
        Txt { visible: root.held !== ""; text: root.held; color: Theme.muted; font.pixelSize: root.size }
        Txt { text: root.key; color: root.tint; font.pixelSize: root.size; font.bold: true }
    }
    Txt { visible: root.does !== ""; text: root.does; color: root.color; font.pixelSize: root.size }
}
