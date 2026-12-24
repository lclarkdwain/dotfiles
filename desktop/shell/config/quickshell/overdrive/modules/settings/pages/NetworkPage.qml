// Wi-Fi networks (connect, disconnect, forget), VPN providers with an add/edit sub-page, NetworkManager VPNs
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
    // the VPN provider being added or edited, or null; the form is a sub-page like the wallpaper grid
    property var editing: null
    property string formPreset: "wireguard"

    function editProvider(p) {
        editing = p ?? { id: "", preset: "wireguard", name: "", iface: "", up: "", down: "" };
        formPreset = editing.preset;
        formName.text = editing.name;
        formIface.text = editing.iface;
        formUp.text = editing.up;
        formDown.text = editing.down;
        contentY = 0;
    }

    inForm: askFor !== null || editing !== null
    function leaveForm() {
        if (askFor !== null) {
            askFor = null;
            say("");
        } else {
            closeEditor();
        }
    }

    function closeEditor() {
        editing = null;
        contentY = 0;
    }

    // WireGuard needs its config name; custom providers need both commands
    readonly property string formProblem: formPreset === "wireguard" && formIface.text.trim() === "" ? "WIREGUARD NEEDS THE CONFIG NAME, E.G. wg0 FOR /etc/wireguard/wg0.conf"
        : formPreset === "custom" && (formUp.text.trim() === "" || formDown.text.trim() === "") ? "CUSTOM PROVIDERS NEED A CONNECT AND A DISCONNECT COMMAND" : ""

    onActed: Vpn.refresh()

    function saveEditor() {
        if (formProblem !== "")
            return;
        Vpn.save({
            id: editing.id || Vpn.newId(),
            preset: formPreset,
            name: formName.text.trim(),
            iface: formIface.text.trim(),
            up: formUp.text.trim(),
            down: formDown.text.trim()
        });
        closeEditor();
    }
    property string status: ""
    pinned: askFor !== null ? 36 : 0
    // network name after the status, masked while redacting
    property string statusName: ""

    function say(text, name) {
        status = text;
        statusName = name || "";
    }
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

    // ---- VPN provider form (sub-page)
    Column {
        visible: root.editing !== null
        width: parent.width
        spacing: 10

        Row {
            spacing: 8

            Button {
                text: "‹  BACK"
                onClicked: root.closeEditor()
            }

            Heading {
                text: root.editing && root.editing.id ? "EDIT VPN PROVIDER" : "ADD VPN PROVIDER"
                topPadding: 0
                anchors.verticalCenter: parent.verticalCenter
            }
        }

        Note {
            width: parent.width
            wrapMode: Text.Wrap
            text: "BUILT-IN PROVIDERS FILL IN THEIR OWN COMMANDS. CUSTOM ONES RUN THE SHELL COMMANDS YOU GIVE. A PROVIDER COUNTS AS CONNECTED WHILE ITS NETWORK INTERFACE EXISTS."
        }

        Flow {
            width: parent.width
            spacing: 8

            Repeater {
                model: Vpn.presetNames

                Button {
                    required property string modelData
                    text: Vpn.presets[modelData].label
                    primary: root.formPreset === modelData
                    onClicked: root.formPreset = modelData
                }
            }
        }

        SettingRow {
            label: "NAME"
            description: "Shown in this list and on the VPN toggle in Controls. Empty: the provider's name."
            Field { id: formName; secret: true; hint: Vpn.presets[root.formPreset].label.toLowerCase() }
        }

        SettingRow {
            label: "INTERFACE"
            description: root.formPreset === "wireguard" ? "The config name: wg0 for /etc/wireguard/wg0.conf. Also how its status is checked."
                : root.formPreset === "custom" ? "Network interface the VPN creates, to show whether it is connected. Without it you get separate CONNECT and DISCONNECT buttons."
                : "Leave empty for the default, " + Vpn.presets[root.formPreset].iface + "."
            Field { id: formIface; hint: root.formPreset === "wireguard" ? "wg0" : Vpn.presets[root.formPreset].iface || "tun0" }
        }

        SettingRow {
            label: "CONNECT COMMAND"
            description: root.formPreset === "custom" ? "Shell command that brings the VPN up." : "Optional; replaces the built-in command."
            Field { id: formUp; width: 340; secret: true; hint: root.formPreset === "custom" ? "e.g. openvpn3 session-start --config work" : "built-in" }
        }

        SettingRow {
            label: "DISCONNECT COMMAND"
            description: root.formPreset === "custom" ? "Shell command that takes it down." : "Optional; replaces the built-in command."
            Field { id: formDown; width: 340; secret: true; hint: root.formPreset === "custom" ? "e.g. openvpn3 session-manage --disconnect --config work" : "built-in" }
        }

        Note {
            visible: root.formProblem !== ""
            text: root.formProblem
            color: Theme.warn
        }

        Row {
            spacing: 8

            Button {
                text: "SAVE"
                primary: true
                enabled: root.formProblem === ""
                onClicked: root.saveEditor()
            }

            Button {
                text: "CANCEL"
                onClicked: root.closeEditor()
            }

            Button {
                visible: root.editing !== null && root.editing.id !== ""
                text: "DELETE"
                confirm: true
                danger: true
                onClicked: {
                    Vpn.remove(root.editing.id);
                    root.closeEditor();
                }
            }
        }
    }

    // ---- overview
    Column {
        visible: root.editing === null
        width: parent.width
        spacing: 10

        SettingsSection {
            title: "WI-FI"


            SettingRow {
                label: "WI-FI"
                description: Net.wifi ? "Connected to " + Redact.mask(Net.wifi.name) + (Net.wired ? ", and wired" : "") : Net.wired ? "Wired connection" : "Not connected"

                Toggle {
                    on: Networking.wifiEnabled
                    onToggled: Networking.wifiEnabled = !Networking.wifiEnabled
                }
            }

            Note {
                visible: root.status !== ""
                text: root.status + Redact.mask(root.statusName)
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
                        function onConnectedChanged() {
                            if (row.modelData.connected && root.statusName === row.modelData.name.toUpperCase())
                                root.say("");
                        }
                        function onConnectionFailed(reason) {
                            root.say("FAILED  //  " + ConnectionFailReason.toString(reason).toUpperCase());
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
                        textFormat: Text.PlainText
                        text: row.modelData.name + (root.secured(row.modelData) ? "  " : "")
                        color: row.modelData.connected ? Theme.bright : Theme.fg
                        font.family: Theme.text
                        font.pixelSize: 13
                        font.weight: Font.DemiBold

                        Redacted {}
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
                            busy: !row.modelData.connected && root.status.startsWith("CONNECTING") && root.statusName === row.modelData.name.toUpperCase()
                            onClicked: {
                                root.askFor = null;
                                if (row.modelData.connected) {
                                    row.modelData.disconnect();
                                } else if (row.modelData.known || !root.secured(row.modelData)) {
                                    root.say("CONNECTING  //  ", row.modelData.name.toUpperCase());
                                    row.modelData.connect();
                                } else {
                                    root.say("PASSWORD NEEDED FOR ", row.modelData.name.toUpperCase());
                                    root.askFor = row.modelData;
                                }
                            }
                        }

                        Button {
                            visible: row.modelData.known
                            text: "FORGET"
                            danger: true
                            confirm: true
                            onClicked: row.modelData.forget()
                        }
                    }
                }
            }

            // pinned: the network asked for may be anywhere in a long list
            Row {
                parent: root
                z: 3
                visible: root.askFor !== null
                spacing: 8

                Field {
                    id: password
                    width: 320
                    password: true
                    hint: "PASSWORD FOR " + (root.askFor ? Redact.mask(root.askFor.name.toUpperCase()) : "")
                    onVisibleChanged: {
                        text = "";
                        if (visible)
                            focusInput();
                    }
                    onAccepted: connectButton.clicked()
                }

                Button {
                    id: connectButton
                    text: "CONNECT"
                    primary: true
                    onClicked: {
                        root.say("CONNECTING  //  ", root.askFor.name.toUpperCase());
                        root.askFor.connectWithPsk(password.text);
                        root.askFor = null;
                    }
                }
            }
        }

        SettingsSection {
            title: "VPN"


            Repeater {
                model: Vpn.providers

                SettingRow {
                    id: provider

                    required property var modelData
                    required property int index
                    readonly property bool up: Vpn.connected(modelData)
                    readonly property bool tracked: Vpn.tracked(modelData)
                    readonly property bool maybeUp: Vpn.maybeUp(modelData)
                    readonly property string missing: Vpn.missingTool(modelData)
                    readonly property string error: Vpn.errors[modelData.id] || ""

                    label: Redact.mask(Vpn.displayName(modelData).toUpperCase()) + (Config.vpn.selected === modelData.id || (!Config.vpn.selected && index === 0) ? "  ·  DEFAULT" : "")
                    description: missing !== "" ? missing + " is not installed"
                        : error !== "" ? error
                        : (Vpn.presets[modelData.preset] ? Vpn.presets[modelData.preset].label.toLowerCase() : "custom") + (Vpn.ifaceOf(modelData) ? "  ·  " + Vpn.ifaceOf(modelData) : "") + (Vpn.busy === modelData.id ? "  ·  working..." : up ? "  ·  connected" : "")
                        + (tracked ? "" : "\n" + (maybeUp ? "Told to connect" : "Status unknown") + "; set its interface to see whether it is up.")

                    Row {
                        spacing: 8

                        Button {
                            text: "DEFAULT"
                            visible: Config.vpn.selected !== provider.modelData.id
                            onClicked: Config.vpn.selected = provider.modelData.id
                        }

                        Button {
                            text: "EDIT"
                            onClicked: root.editProvider(provider.modelData)
                        }

                        Button {
                            visible: !provider.tracked
                            text: "CONNECT"
                            primary: !provider.maybeUp
                            enabled: Vpn.busy === ""
                            onClicked: Vpn.setProvider(provider.modelData, true)
                        }

                        Button {
                            visible: !provider.tracked
                            text: "DISCONNECT"
                            primary: provider.maybeUp
                            enabled: Vpn.busy === "" || (Vpn.busy === provider.modelData.id && provider.maybeUp)
                            onClicked: Vpn.setProvider(provider.modelData, false)
                        }

                        Toggle {
                            visible: provider.tracked
                            on: provider.up
                            onToggled: Vpn.toggleProvider(provider.modelData)
                        }
                    }
                }
            }

            Note {
                visible: Vpn.providers.length === 0
                text: "NO VPN PROVIDERS YET. ADD WIREGUARD, CLOUDFLARE WARP, TAILSCALE, NETBIRD OR YOUR OWN COMMANDS."
            }

            Row {
                spacing: 8

                Button {
                    text: "+  ADD PROVIDER"
                    primary: true
                    onClicked: root.editProvider(null)
                }

                Button {
                    text: "IMPORT OR EDIT IN NETWORKMANAGER"
                    onClicked: Jobs.open("the connection editor", ["nm-connection-editor"])
                }
            }
        }

        SettingsSection {
            visible: Vpn.connections.length > 0
            title: "NETWORKMANAGER VPN"

            Repeater {
                model: Vpn.connections

                SettingRow {
                    id: vpn
                    required property var modelData
                    label: Redact.mask(modelData.name.toUpperCase())
                    description: modelData.type === "wireguard" ? "WireGuard" : "VPN"

                    Toggle {
                        on: vpn.modelData.active
                        onToggled: {
                            const c = vpn.modelData;
                            root.act("VPN " + c.name + (c.active ? " OFF" : " ON"), ["nmcli", "connection", c.active ? "down" : "up", "id", c.name]);
                        }
                    }
                }
            }
        }
    }
}
