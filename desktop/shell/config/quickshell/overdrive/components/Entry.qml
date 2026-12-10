// Entry: one line of a list or a settings page: optional glyph, label and description on the left, a control
// (or a › when it leads somewhere) on the right. clickable rows light on hover; selected marks the current one.
import QtQuick
import qs.theme

Item {
    id: root

    property string glyph: ""
    property string label: ""
    property string description: ""
    property bool clickable: false
    property bool selected: false
    // shows a › for a row that opens something
    property bool leads: false
    property bool divider: true
    property color sign: Theme.accent
    // description covered while redacting
    property bool secret: false
    default property alias control: slot.data
    readonly property alias hovered: area.containsMouse
    signal clicked

    implicitHeight: Math.max(Tokens.px(36), Math.max(text.implicitHeight, slot.childrenRect.height) + 2 * Tokens.s4)
    width: parent ? parent.width : 0

    Rectangle {
        anchors.fill: parent
        color: root.selected ? Qt.alpha(root.sign, 0.12) : area.containsMouse && root.clickable ? Qt.alpha(Theme.raised, 0.5) : "transparent"

        Behavior on color { ColorAnimation { duration: Tokens.snap } }
    }

    Rectangle {
        visible: root.selected
        width: 2
        height: parent.height
        color: root.sign
    }

    Rectangle {
        visible: root.divider
        anchors.bottom: parent.bottom
        width: parent.width
        height: 1
        color: Qt.alpha(Theme.line, 0.7)
    }

    Text {
        id: glyphText
        visible: root.glyph !== ""
        x: Tokens.s5
        anchors.verticalCenter: parent.verticalCenter
        text: root.glyph
        color: root.selected ? root.sign : Theme.fg
        font.family: Theme.icon
        font.pixelSize: Tokens.lead
    }

    Column {
        id: text
        anchors.left: glyphText.visible ? glyphText.right : parent.left
        anchors.leftMargin: Tokens.s5
        anchors.right: slot.left
        anchors.rightMargin: Tokens.s6
        anchors.verticalCenter: parent.verticalCenter
        spacing: Tokens.s1

        Txt {
            width: parent.width
            text: root.label
            color: root.selected ? Theme.bright : Theme.fg
            font.family: Theme.ui
            font.pixelSize: Tokens.row
            font.bold: true
            font.letterSpacing: 1
        }

        Txt {
            width: parent.width
            visible: root.description !== ""
            text: root.description
            elide: Text.ElideNone
            wrapMode: Text.Wrap
            color: Theme.muted

            Redacted { when: root.secret }
        }
    }

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: root.clickable
        enabled: root.clickable
        cursorShape: Qt.PointingHandCursor
        onClicked: root.clicked()
    }

    // above the row's own MouseArea, so a control in it takes its own clicks
    Row {
        id: slot
        anchors.right: parent.right
        anchors.rightMargin: Tokens.s5
        anchors.verticalCenter: parent.verticalCenter
        spacing: Tokens.s4

        Txt {
            visible: root.leads
            text: "›"
            role: "value"
            color: root.selected || area.containsMouse ? root.sign : Theme.muted
            font.pixelSize: Tokens.title
            height: Tokens.px(16)
            verticalAlignment: Text.AlignVCenter
            anchors.verticalCenter: parent.verticalCenter
        }
    }
}
