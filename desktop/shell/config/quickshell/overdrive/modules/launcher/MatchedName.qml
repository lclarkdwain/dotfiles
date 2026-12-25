// A name with the typed letters lit: three plain texts, never markup, since names come from outside
import QtQuick
import qs.components
import qs.theme

Item {
    id: root

    property string text: ""
    property string term: ""
    property int size: 17
    property color color: Theme.fg
    property string family: Theme.ui
    readonly property int at: term === "" ? -1 : text.toLowerCase().indexOf(term)
    readonly property real textWidth: Math.min(width, before.implicitWidth + match.implicitWidth + after.implicitWidth)

    implicitHeight: before.implicitHeight

    component Part: Txt {
        color: root.color
        font.family: root.family
        font.pixelSize: root.size
        font.bold: true
    }

    Part {
        id: before
        width: Math.min(implicitWidth, root.width)
        text: root.at < 0 ? root.text : root.text.slice(0, root.at)
    }
    Part {
        id: match
        x: before.width
        width: Math.max(0, Math.min(implicitWidth, root.width - x))
        text: root.at < 0 ? "" : root.text.slice(root.at, root.at + root.term.length)
        color: Theme.accent
    }
    Part {
        id: after
        x: match.x + match.width
        width: Math.max(0, Math.min(implicitWidth, root.width - x))
        text: root.at < 0 ? "" : root.text.slice(root.at + root.term.length)
    }
}
