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
        // stays up while the frame switches off; the keyboard is let go at once
        visible: root.open || frame.present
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

        Draft {
            id: frame

            anchors.centerIn: parent
            width: Tokens.px(460)
            height: head + pad * 0.6 + body.implicitHeight + pad
            shown: root.open
            tvOff: true
            title: "SSH PASSPHRASE"
            tag: "OVERDRIVE"
            sign: Theme.sign.security

            Column {
                id: body
                width: parent.width
                spacing: Tokens.s4

                Txt {
                    width: parent.width
                    wrapMode: Text.Wrap
                    role: "body"
                    text: Redact.mask(root.prompt)
                    color: Theme.bright
                }

                Txt {
                    width: parent.width
                    wrapMode: Text.Wrap
                    role: "caption"
                    text: "ASKED FOR OVERDRIVE'S OWN SSH. ENTER UNLOCKS, ESC CANCELS."
                    color: Qt.alpha(Theme.sign.security, 0.8)
                }

                // the field: a drafting underline that lights while typing
                Item {
                    width: parent.width
                    height: Tokens.px(30)

                    TextInput {
                        id: input
                        anchors.fill: parent
                        verticalAlignment: TextInput.AlignVCenter
                        clip: true
                        echoMode: TextInput.Password
                        passwordCharacter: "•"
                        color: Theme.bright
                        font.family: Theme.mono
                        font.pixelSize: Tokens.px(14)
                        Keys.onReturnPressed: root.finish("ok " + text)
                        Keys.onEnterPressed: root.finish("ok " + text)
                        Keys.onEscapePressed: root.finish("cancel")
                    }
                    Rectangle {
                        anchors.bottom: parent.bottom
                        width: parent.width
                        height: 1
                        color: input.activeFocus ? Theme.sign.security : Qt.alpha(Theme.sign.security, 0.35)
                    }
                }

                Row {
                    spacing: Tokens.s3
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
