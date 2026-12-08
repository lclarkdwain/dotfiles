// One component in the gallery: its name, how many old uses are left, and its states side by side.
// `legacy` holds the old component it replaces, shown when the gallery compares old and new.
import QtQuick
import qs.components
import qs.theme

Rectangle {
    id: root

    property string title: ""
    property string note: ""
    // "new", "old" or "both"
    property string mode: "new"
    default property alias content: fresh.data
    property alias legacy: old.data
    readonly property bool hasLegacy: old.children.length > 0

    width: parent ? parent.width : 0
    implicitHeight: column.implicitHeight + 2 * Tokens.s6
    color: Qt.alpha(Theme.surface, 0.72)
    border.color: Theme.line

    Column {
        id: column
        x: Tokens.s6
        y: Tokens.s6
        width: parent.width - 2 * Tokens.s6
        spacing: Tokens.s5

        Item {
            width: parent.width
            height: titleText.implicitHeight

            Txt {
                id: titleText
                role: "heading"
                text: root.title
            }

            Txt {
                anchors.right: parent.right
                role: "caption"
                text: root.note
                color: Theme.dim
            }
        }

        Txt {
            visible: root.mode !== "new" && root.hasLegacy
            role: "caption"
            text: "NEW"
            color: Theme.accent
        }

        Flow {
            id: fresh
            visible: root.mode !== "old" || !root.hasLegacy
            width: parent.width
            spacing: Tokens.s7
        }

        Txt {
            visible: root.mode !== "new" && root.hasLegacy
            role: "caption"
            text: "OLD"
            color: Theme.warn
        }

        Flow {
            id: old
            visible: root.mode !== "new"
            width: parent.width
            spacing: Tokens.s7
        }
    }
}
