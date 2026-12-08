// Single-line text input in a bordered box; accepted(text) on Enter
import QtQuick
import qs.theme

Rectangle {
    id: root

    property alias text: input.text
    property string hint: ""
    // covered while redacting, except while being edited
    property bool secret: false
    // dots instead of the characters typed
    property bool password: false
    signal accepted(string text)
    signal cancelled

    function focusInput() {
        input.forceActiveFocus();
    }

    implicitWidth: 240
    implicitHeight: 28
    color: Theme.mantle
    border.color: input.activeFocus ? Theme.accent : Theme.line

    TextInput {
        id: input
        anchors.fill: parent
        anchors.leftMargin: 8
        anchors.rightMargin: 8
        verticalAlignment: TextInput.AlignVCenter
        clip: true
        color: Theme.fg
        selectionColor: Theme.selection
        font.family: Theme.mono
        font.pixelSize: 12
        echoMode: root.password ? TextInput.Password : TextInput.Normal
        // reported, then passed on, so a panel around the field still closes on Escape
        Keys.onEscapePressed: event => {
            root.cancelled();
            event.accepted = false;
        }
        onAccepted: root.accepted(text)

        Text {
            anchors.verticalCenter: parent.verticalCenter
            visible: !parent.text && !parent.activeFocus
            text: root.hint
            color: Theme.dim
            font: parent.font
        }

        Redacted { when: root.secret && !input.activeFocus }
    }
}
