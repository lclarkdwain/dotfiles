// Wi-Fi networks (connect, disconnect, forget) and VPN connections
import QtQuick
import Quickshell
import Quickshell.Networking
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    property var askFor: null
    property string status: ""
    readonly property var device: Net.wifiDevice
    readonly property var networks: device ? device.networks.values.filter(n => n.name).slice().sort((a, b) => (b.connected - a.connected) || (b.known - a.known) || (b.signalStrength - a.signalStrength)) : []

    function pct(n) {
        return Math.round(n.signalStrength > 1 ? n.signalStrength : n.signalStrength * 100);
    }

    function secured(n) {
        return n.security !== WifiSecurityType.Open && n.security !== WifiSecurityType.Owe;
    }

    Component.onCompleted: {
        if (device)
            device.scannerEnabled = true;
        Vpn.viewers += 1;
    }
    Component.onDestruction: {
        if (device)
            device.scannerEnabled = false;
        Vpn.viewers -= 1;
    }

    Heading { text: "◆  WI-FI"; topPadding: 0 }

    SettingRow {
        label: "WI-FI"
        description: Net.wifi ? "Connected to " + Net.wifi.name + (Net.wired ? ", and wired" : "") : Net.wired ? "Wired connection" : "Not connected"

        Toggle {
            on: Networking.wifiEnabled
            onToggled: Networking.wifiEnabled = !Networking.wifiEnabled
        }
    }

    Note {
        visible: root.status !== ""
        text: root.status
        color: root.status.startsWith("FAILED") ? Theme.warn : Theme.accentHi
    }

    Repeater {
        model: root.networks

        ListRow {
            id: row

            required property var modelData

            width: parent.width
            height: 36
            active: modelData.connected

            Connections {
                target: row.modelData
                function onConnectionFailed(reason) {
                    root.status = "FAILED  //  " + ConnectionFailReason.toString(reason).toUpperCase();
                    if (root.secured(row.modelData))
                        root.askFor = row.modelData;
                }
            }

            Row {
                x: 12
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
                x: 42
                width: parent.width - 330
                anchors.verticalCenter: parent.verticalCenter
                elide: Text.ElideRight
                text: row.modelData.name + (root.secured(row.modelData) ? "  " : "")
                color: row.modelData.connected ? Theme.bright : Theme.fg
                font.family: Theme.text
                font.pixelSize: 13
                font.weight: Font.DemiBold
            }

            Row {
                anchors.right: parent.right
                anchors.rightMargin: 8
                anchors.verticalCenter: parent.verticalCenter
                spacing: 6

                Note {
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.pct(row.modelData) + "%"
                }

                Button {
                    text: row.modelData.connected ? "DISCONNECT" : "CONNECT"
                    onClicked: {
                        root.askFor = null;
                        if (row.modelData.connected) {
                            row.modelData.disconnect();
                        } else if (row.modelData.known || !root.secured(row.modelData)) {
                            root.status = "CONNECTING  //  " + row.modelData.name.toUpperCase();
                            row.modelData.connect();
                        } else {
                            root.status = "PASSWORD NEEDED FOR " + row.modelData.name.toUpperCase();
                            root.askFor = row.modelData;
                        }
                    }
                }

                Button {
                    visible: row.modelData.known
                    text: "FORGET"
                    danger: true
                    onClicked: row.modelData.forget()
                }
            }
        }
    }

    Row {
        visible: root.askFor !== null
        spacing: 8

        Field {
            id: password
            width: 320
            hint: "PASSWORD"
            onVisibleChanged: if (visible) { text = ""; forceActiveFocus(); }
            onAccepted: connectButton.clicked()
        }

        Button {
            id: connectButton
            text: "CONNECT"
            primary: true
            onClicked: {
                root.status = "CONNECTING  //  " + root.askFor.name.toUpperCase();
                root.askFor.connectWithPsk(password.text);
                root.askFor = null;
            }
        }
    }

    Heading { text: "◆  VPN" }

    Repeater {
        model: Vpn.connections

        SettingRow {
            id: vpn
            required property var modelData
            label: modelData.name.toUpperCase()
            description: modelData.type === "wireguard" ? "WireGuard" : "VPN"

            Toggle {
                on: vpn.modelData.active
                onToggled: {
                    const c = vpn.modelData;
                    Quickshell.execDetached(["nmcli", "connection", c.active ? "down" : "up", "id", c.name]);
                }
            }
        }
    }

    Note {
        visible: Vpn.connections.length === 0
        text: "NO VPN CONNECTIONS. ADD ONE IN THE ADVANCED EDITOR."
    }

    Button {
        text: "ADVANCED  (nm-connection-editor)"
        onClicked: Quickshell.execDetached(["nm-connection-editor"])
    }
}
