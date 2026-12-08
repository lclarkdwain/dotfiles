// Collapsible group of rows under a header line; clicking the header folds it. The header's right side
// takes small items such as a count chip or a switch.
import QtQuick
import qs.theme

Column {
    id: root

    property string title: ""
    property string note: ""
    property string glyph: ""
    property bool expanded: true
    property bool collapsible: true
    property color sign: Theme.accent
    default property alias content: body.data
    property alias headerRight: right.data

    width: parent ? parent.width : 0

    Item {
        id: header
        width: root.width
        height: Tokens.px(38)

        HudFrame {
            anchors.fill: parent
            sub: true
            sign: area.containsMouse && root.collapsible ? root.sign : Theme.line
            fill: Qt.alpha(Theme.surface, 0.7)
        }

        Row {
            x: Tokens.s5
            anchors.verticalCenter: parent.verticalCenter
            spacing: Tokens.s4

            Txt {
                visible: root.collapsible
                text: "▸"
                color: root.expanded ? root.sign : Theme.muted
                rotation: root.expanded ? 90 : 0
                anchors.verticalCenter: parent.verticalCenter

                Behavior on rotation { NumberAnimation { duration: Tokens.snap } }
            }

            Text {
                visible: root.glyph !== ""
                text: root.glyph
                color: root.sign
                font.family: Theme.icon
                font.pixelSize: Tokens.row
                anchors.verticalCenter: parent.verticalCenter
            }

            Txt {
                role: "label"
                text: root.title
                color: root.expanded ? Theme.fg : Theme.muted
                anchors.verticalCenter: parent.verticalCenter
            }

            Txt {
                visible: root.note !== ""
                role: "caption"
                text: root.note
                anchors.verticalCenter: parent.verticalCenter
            }
        }

        MouseArea {
            id: area
            anchors.fill: parent
            hoverEnabled: root.collapsible
            enabled: root.collapsible
            cursorShape: Qt.PointingHandCursor
            onClicked: root.expanded = !root.expanded
        }

        Row {
            id: right
            anchors.right: parent.right
            anchors.rightMargin: Tokens.s5
            anchors.verticalCenter: parent.verticalCenter
            spacing: Tokens.s4
        }
    }

    Item {
        width: root.width
        height: root.expanded ? body.implicitHeight + Tokens.s4 : 0
        clip: true

        Behavior on height { NumberAnimation { duration: Tokens.move; easing.type: Easing.OutCubic } }

        Column {
            id: body
            y: Tokens.s2
            x: Tokens.s5
            width: parent.width - Tokens.s5
            opacity: root.expanded ? 1 : 0

            Behavior on opacity { NumberAnimation { duration: Tokens.snap } }
        }
    }
}
