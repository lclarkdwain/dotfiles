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

    // only overdrive-askpass's own sockets: an answer never goes anywhere else
    readonly property var socketPattern: new RegExp("^" + (Quickshell.env("XDG_RUNTIME_DIR") || "/nonexistent").replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + "/overdrive/askpass-[0-9a-f]+\\.sock$")

    // "ok <secret>" or "cancel", on the request's own socket, so a later ask cannot redirect it;
    // the field is cleared before the socket even connects
    function finish(line) {
        open = false;
        input.text = "";
        replySocket.createObject(root, { path: socketPath, line: line }).connected = true;
    }

    IpcHandler {
        target: "askpass"

        function ask(prompt: string, socket: string): void {
            if (!root.socketPattern.test(socket))
                return;
            if (root.open)
                root.finish("cancel");
            root.prompt = prompt;
            root.socketPath = socket;
            root.open = true;
            Sounds.play("armed");
        }
    }

    Component {
        id: replySocket

        Socket {
            property string line

            onConnectedChanged: {
                if (!connected)
                    return;
                write(line + "\n");
                flush();
                line = "";
                connected = false;
                destroy();
            }
            // the helper gave up (timeout): drop the answer rather than keep it
            onError: {
                line = "";
                destroy();
            }
        }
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
