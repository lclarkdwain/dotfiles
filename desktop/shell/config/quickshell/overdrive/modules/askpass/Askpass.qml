// Passphrase dialog for Overdrive's own ssh runs (ADR 0015, 0020): overdrive-askpass calls
// ask(prompt, socket) and waits on that socket; the answer goes back over it and nowhere else.
import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    property string prompt: ""
    property string socketPath: ""
    property bool open: false
    property string reply: ""

    // "ok <secret>" or "cancel"; the field is cleared before the socket even connects
    function finish(line) {
        reply = line;
        open = false;
        input.text = "";
        sock.connected = true;
    }

    IpcHandler {
        target: "askpass"

        function ask(prompt: string, socket: string): void {
            if (root.open)
                root.finish("cancel");
            root.prompt = prompt;
            root.socketPath = socket;
            root.open = true;
            Sounds.play("armed");
        }
    }

    Socket {
        id: sock
        path: root.socketPath
        onConnectedChanged: {
            if (!connected)
                return;
            write(root.reply + "\n");
            flush();
            root.reply = "";
            connected = false;
        }
        // the helper gave up (timeout): drop the answer rather than keep it
        onError: root.reply = ""
    }

    PanelWindow {
        visible: root.open
        anchors.top: true
        anchors.bottom: true
        anchors.left: true
        anchors.right: true
        color: Qt.alpha(Theme.crust, 0.85)
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-askpass"
        WlrLayershell.keyboardFocus: root.open ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None

        onVisibleChanged: if (visible) input.forceActiveFocus()

        Card {
            anchors.centerIn: parent
            width: 460
            height: body.implicitHeight + 40

            Column {
                id: body
                anchors.fill: parent
                anchors.margins: 20
                spacing: 12

                Heading { text: "SSH PASSPHRASE" }

                Text {
                    width: parent.width
                    wrapMode: Text.Wrap
                    text: Redact.mask(root.prompt)
                    color: Theme.fg
                    font.family: Theme.ui
                    font.pixelSize: 13
                }

                Note {
                    width: parent.width
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                    text: "ASKED FOR OVERDRIVE'S OWN SSH. ESC CANCELS."
                }

                Rectangle {
                    width: parent.width
                    height: 30
                    color: Theme.mantle
                    border.color: input.activeFocus ? Theme.accent : Theme.line

                    TextInput {
                        id: input
                        anchors.fill: parent
                        anchors.leftMargin: 8
                        anchors.rightMargin: 8
                        verticalAlignment: TextInput.AlignVCenter
                        clip: true
                        echoMode: TextInput.Password
                        passwordCharacter: "•"
                        color: Theme.fg
                        font.family: Theme.mono
                        font.pixelSize: 13
                        Keys.onReturnPressed: root.finish("ok " + text)
                        Keys.onEnterPressed: root.finish("ok " + text)
                        Keys.onEscapePressed: root.finish("cancel")
                    }
                }

                Row {
                    spacing: 8
                    anchors.right: parent.right

                    Button {
                        text: "CANCEL"
                        onClicked: root.finish("cancel")
                    }

                    Button {
                        text: "UNLOCK"
                        primary: true
                        onClicked: root.finish("ok " + input.text)
                    }
                }
            }
        }
    }
}
