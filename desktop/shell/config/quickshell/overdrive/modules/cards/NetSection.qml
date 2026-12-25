// Network controls for the NET card and Controls: the Wi-Fi switch, nearby networks (strongest first, the
// connected one on top), a password prompt for a new secured network, and the advanced editor. Scans only
// while shown. Network names are redacted while privacy redaction is on.
import QtQuick
import Quickshell
import Quickshell.Networking
import qs.components
import qs.services
import qs.theme

Column {
    id: root

    property string status: ""
    // the network name after the status, masked while redacting
    property string statusName: ""
    property var askFor: null

    readonly property var device: Net.wifiDevice
    readonly property int most: 9
    readonly property var networks: found.slice(0, most)
    readonly property var found: device ? device.networks.values.filter(n => n.name).slice().sort((a, b) => (b.connected - a.connected) || (b.signalStrength - a.signalStrength)) : []

    function say(text: string, name: string) {
        status = text;
        statusName = name || "";
    }
    function pct(n: var): int {
        return Math.round(n.signalStrength > 1 ? n.signalStrength : n.signalStrength * 100);
    }
    function bars(n: var): string {
        const p = pct(n);
        return p > 75 ? "󰤨" : p > 50 ? "󰤥" : p > 25 ? "󰤢" : "󰤟";
    }
    function secured(n: var): bool {
        return n.security !== WifiSecurityType.Open && n.security !== WifiSecurityType.Owe;
    }
    function activate(n: var) {
        askFor = null;
        if (n.connected) {
            say("DISCONNECTING  //  ", n.name.toUpperCase());
            n.disconnect();
        } else if (n.known || !secured(n)) {
            say("CONNECTING  //  ", n.name.toUpperCase());
            n.connect();
        } else {
            say("PASSWORD REQUIRED", "");
            askFor = n;
        }
    }
    function scan(on: bool) {
        if (device)
            device.scannerEnabled = on;
    }

    spacing: Tokens.s3

    Component.onCompleted: scan(visible)
    Component.onDestruction: scan(false)
    onVisibleChanged: {
        scan(visible);
        if (!visible) {
            askFor = null;
            say("", "");
        }
    }

    Repeater {
        model: root.networks
        Item {
            required property var modelData
            Connections {
                target: modelData
                function onConnectionFailed(reason) {
                    root.say("FAILED  //  " + ConnectionFailReason.toString(reason).toUpperCase(), "");
                    if (root.secured(modelData))
                        root.askFor = modelData;
                }
            }
        }
    }

    // status line and the radio switch
    Item {
        width: parent.width
        height: wifiSwitch.implicitHeight

        Txt {
            role: "caption"
            width: parent.width - wifiSwitch.width - Tokens.s4
            elide: Text.ElideRight
            anchors.verticalCenter: parent.verticalCenter
            text: root.status !== "" ? root.status + Redact.mask(root.statusName) : !Networking.wifiEnabled ? "WI-FI OFF" : root.found.length + (root.found.length === 1 ? " NETWORK NEARBY" : " NETWORKS NEARBY")
            color: root.status.startsWith("FAILED") || root.status.startsWith("PASSWORD") ? Theme.warn : Theme.muted
        }
        Switch {
            id: wifiSwitch
            anchors.right: parent.right
            label: "WI-FI"
            on: Networking.wifiEnabled
            sign: Theme.sign.network
            onToggled: Networking.wifiEnabled = !Networking.wifiEnabled
        }
    }

    Section {
        width: parent.width
        light: true
        title: "NETWORKS"
        collapsible: false
        sign: Theme.sign.network

        Repeater {
            model: root.networks
            Entry {
                id: row
                required property var modelData
                width: parent.width
                glyph: root.bars(modelData)
                label: modelData.name
                secret: true
                description: (root.secured(modelData) ? "SECURED  ·  " : "OPEN  ·  ") + root.pct(modelData) + "%"
                clickable: true
                selected: modelData.connected
                sign: Theme.sign.network
                onClicked: root.activate(modelData)

                Chip {
                    visible: row.modelData.connected || row.modelData.known
                    text: row.modelData.connected ? "CONNECTED" : "SAVED"
                    tone: row.modelData.connected ? "on" : "neutral"
                    sign: Theme.sign.network
                }
            }
        }
    }

    Entry {
        visible: root.found.length > root.most
        width: parent.width
        label: (root.found.length - root.most) + " MORE"
        description: "The full list is in Settings"
        leads: true
        clickable: true
        sign: Theme.sign.network
        onClicked: Panels.openSettings(SettingsPages.pages.findIndex(p => p.file === "NetworkPage"))
    }

    // the password for a new secured network
    Field {
        id: key
        visible: root.askFor !== null
        width: parent.width
        password: true
        hint: "PASSWORD FOR " + (root.askFor ? Redact.mask(root.askFor.name.toUpperCase()) : "")
        onVisibleChanged: {
            text = "";
            if (visible)
                focusInput();
        }
        onAccepted: t => {
            root.say("CONNECTING  //  ", root.askFor.name.toUpperCase());
            root.askFor.connectWithPsk(t);
            root.askFor = null;
        }
        onCancelled: root.askFor = null
    }

    Entry {
        width: parent.width
        glyph: "󰒓"
        label: "ADVANCED"
        description: "Saved networks, VPN, wired: the connection editor"
        leads: true
        clickable: true
        sign: Theme.sign.network
        onClicked: Jobs.open("the connection editor", ["nm-connection-editor"])
    }
}
