// Text of several lines in a bordered box that grows with it. Enter makes a new line, Ctrl+Enter accepts
import QtQuick
import qs.services
import qs.theme

Rectangle {
    id: root

    property alias text: input.text
    property string hint: ""
    property int lines: 4
    // covered while redacting, except while being edited
    property bool secret: false
    signal accepted

    readonly property bool navigable: true
    function takeFocus() {
        if (secret && Redact.active)
            root.forceActiveFocus(Qt.TabFocusReason);
        else
            input.forceActiveFocus(Qt.TabFocusReason);
    }
    Keys.onPressed: event => {
        if (root.activeFocus)
            ring.key(event);
    }
    FocusRing { id: ring; onPressed: input.forceActiveFocus() }

    implicitWidth: 240
    implicitHeight: Math.max(input.implicitHeight, lines * metrics.height) + 2 * Tokens.s4
    color: Theme.mantle
    border.color: input.activeFocus ? Theme.accent : Theme.line

    FontMetrics { id: metrics; font: input.font }
    MouseArea { anchors.fill: parent; cursorShape: Qt.IBeamCursor; onClicked: input.forceActiveFocus() }

    TextEdit {
        id: input
        anchors.fill: parent
        anchors.margins: Tokens.s4
        clip: true
        color: Theme.fg
        selectionColor: Theme.selection
        selectByMouse: true
        textFormat: TextEdit.PlainText
        wrapMode: TextEdit.Wrap
        font.family: Theme.ui
        font.pixelSize: Tokens.body
        // Tab moves on, as in every other field, instead of being typed
        Keys.onPressed: event => {
            const tab = event.key === Qt.Key_Tab || event.key === Qt.Key_Backtab;
            const enter = event.key === Qt.Key_Return || event.key === Qt.Key_Enter;
            event.accepted = tab || enter && (event.modifiers & Qt.ControlModifier);
            if (event.accepted && enter)
                root.accepted();
            for (let i = root.parent; event.accepted && tab && i; i = i.parent)
                if (typeof i.tab === "function")
                    return i.tab(event.key === Qt.Key_Backtab);
        }

        Text {
            visible: !parent.text
            width: parent.width
            wrapMode: Text.Wrap
            text: root.hint
            color: Theme.dim
            font: parent.font
        }

        Redacted { when: root.secret && !input.activeFocus }
    }
}
