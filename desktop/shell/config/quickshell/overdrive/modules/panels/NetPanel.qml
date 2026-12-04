// Wi-Fi drop-down: radio switch, nearby networks, password prompt for new secured ones
import QtQuick
import Quickshell
import Quickshell.Networking
import qs.components
import qs.services
import qs.theme

DropWindow {
    id: root

    property string status: ""
    // network name after the status, masked while redacting
    property string statusName: ""

    function say(text, name) {
        status = text;
        statusName = name || "";
    }
    property var askFor: null

    readonly property var device: Net.wifiDevice
    readonly property var networks: device ? device.networks.values.filter(n => n.name).slice().sort((a, b) => (b.connected - a.connected) || (b.signalStrength - a.signalStrength)).slice(0, 9) : []

    function pct(n) {
        return Math.round(n.signalStrength > 1 ? n.signalStrength : n.signalStrength * 100);
    }

    function secured(n) {
        return n.security !== WifiSecurityType.Open && n.security !== WifiSecurityType.Owe;
    }

    function activate(n) {
        askFor = null;
        if (n.connected) {
            say("DISCONNECTING  //  ", n.name.toUpperCase());
            n.disconnect();
        } else if (n.known || !secured(n)) {
            say("CONNECTING  //  ", n.name.toUpperCase());
            n.connect();
        } else {
            say("PASSWORD REQUIRED");
            askFor = n;
        }
    }

    name: "net"
    title: "NETWORK"
    sign: Theme.sign.network
    subtitle: "WI-FI"
    exclusiveKeys: askFor !== null
    frameWidth: 420
    frameHeight: 140 + networks.length * 38 + (askFor !== null ? 46 : 0)
    onVisibleChanged: {
        if (device)
            device.scannerEnabled = visible;
        if (!visible) {
            askFor = null;
            say("");
        }
    }

    headerRight: Toggle {
        label: "WIFI"
        on: Networking.wifiEnabled
        onToggled: Networking.wifiEnabled = !Networking.wifiEnabled
    }

    Repeater {
        model: root.networks

        Item {
            required property var modelData

            Connections {
                target: modelData
                function onConnectionFailed(reason) {
                    root.say("FAILED  //  " + ConnectionFailReason.toString(reason).toUpperCase());
                    if (root.secured(modelData))
                        root.askFor = modelData;
                }
            }
        }
    }

    Column {
        width: parent.width
        spacing: 6

        Note {
            width: parent.width
            text: root.status !== "" ? root.status + Redact.mask(root.statusName) : !Networking.wifiEnabled ? "WI-FI OFF" : root.networks.length + " NETWORKS NEARBY"
            color: root.status.startsWith("FAILED") || root.status.startsWith("PASSWORD") ? Theme.warn : Theme.dim
        }

        Repeater {
            model: root.networks

            ListRow {
                id: row

                required property var modelData

                width: parent.width
                active: modelData.connected
                onClicked: root.activate(modelData)

                Row {
                    x: 10
                    height: 14
                    spacing: 2
                    anchors.verticalCenter: parent.verticalCenter

                    Repeater {
                        model: 4

                        Rectangle {
                            required property int index
                            width: 4
                            height: 5 + index * 3
                            anchors.bottom: parent.bottom
                            color: root.pct(row.modelData) > index * 25 ? Theme.accent : Theme.line
                        }
                    }
                }

                Text {
                    x: 40
                    width: parent.width - 170
                    anchors.verticalCenter: parent.verticalCenter
                    elide: Text.ElideRight
                    text: row.modelData.name
                    color: row.modelData.connected ? Theme.bright : Theme.fg
                    font.family: Theme.text
                    font.pixelSize: 13
                    font.weight: Font.DemiBold

                    Redacted {}
                }

                Row {
                    anchors.right: parent.right
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 8

                    Text {
                        visible: root.secured(row.modelData)
                        text: "\u{f033e}"
                        color: Theme.dim
                        font.family: Theme.mono
                        font.pixelSize: 11
                    }

                    Text {
                        text: root.pct(row.modelData) + "%"
                        color: Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 11
                    }

                    Badge {
                        visible: row.modelData.connected || row.modelData.known
                        text: row.modelData.connected ? "CONNECTED" : "SAVED"
                        on: row.modelData.connected
                    }
                }
            }
        }

        Rectangle {
            visible: root.askFor !== null
            width: parent.width
            height: 40
            color: Theme.surface
            border.color: Theme.warn

            Text {
                x: 10
                anchors.verticalCenter: parent.verticalCenter
                text: "KEY ›"
                color: Theme.warn
                font.family: Theme.ui
                font.pixelSize: 12
                font.bold: true
            }

            TextInput {
                id: password

                function submit() {
                    root.say("CONNECTING  //  ", root.askFor.name.toUpperCase());
                    root.askFor.connectWithPsk(text);
                    root.askFor = null;
                }

                x: 60
                width: parent.width - 70
                anchors.verticalCenter: parent.verticalCenter
                echoMode: TextInput.Password
                color: Theme.fg
                font.family: Theme.mono
                font.pixelSize: 13
                onVisibleChanged: {
                    text = "";
                    if (visible)
                        forceActiveFocus();
                }
                Keys.onReturnPressed: submit()
                Keys.onEnterPressed: submit()
                Keys.onEscapePressed: {
                    root.askFor = null;
                    root.refocus();
                }
            }
        }

        Note {
            text: "[CLICK] CONNECT / DISCONNECT      [SETTINGS] ADVANCED"

            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: {
                    Quickshell.execDetached(["nm-connection-editor"]);
                    Panels.close();
                }
            }
        }
    }
}
