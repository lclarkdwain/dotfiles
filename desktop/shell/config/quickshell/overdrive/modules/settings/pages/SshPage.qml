// SSH (ADR 0019): identities, keys, known hosts, keys on GitHub and this machine's server mode.
// The page only runs `overdrive ssh`. Root steps ask through polkit, key passphrases through the
// shell's dialog; a typed confirmation, a new passphrase or a pairing still opens a terminal.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: listP.running || hostsP.running || serverP.running || authP.running

    property var list: null
    property var hosts: []
    property var server: null
    property var authorized: []
    property var github: null
    property string status: ""
    property bool statusBad: false
    toast: status
    toastBad: statusBad
    toastBusy: busy
    property bool busy: false

    function load() {
        listP.running = true;
        hostsP.running = true;
        serverP.running = true;
        authP.running = true;
    }

    function envelope(text) {
        try {
            return JSON.parse(text);
        } catch (e) {
            const lines = text.trim().split("\n");
            try {
                return JSON.parse(lines[lines.length - 1]);
            } catch (e2) {
                return null;
            }
        }
    }

    function errorsOf(env) {
        if (!env)
            return "overdrive gave no answer";
        return (env.messages || []).filter(m => m.level === "error" || m.level === "warn").map(m => m.text).join("\n") || "failed (exit " + env.exit + ")";
    }

    function quote(s) {
        return "'" + String(s).replace(/'/g, "'\\''") + "'";
    }

    // the page reloads when the terminal's command ends, and once soon after it opens
    function inTerminal(args) {
        Jobs.open("a terminal", [...Config.promptTerminal, "sh", "-c", args.map(quote).join(" ") + "; qs -c overdrive ipc call sshpage reload >/dev/null 2>&1; printf '\\npress enter to close'; read -r _"]);
        reloadLater.restart();
    }

    // a short command with no questions; its outcome goes to the status line
    function background(label, args) {
        busy = true;
        status = label + "…";
        statusBad = false;
        bgP.label = label;
        bgP.command = ["overdrive", "--json", ...args];
        bgP.running = true;
    }

    function ago(t) {
        if (!t)
            return "";
        return new Date(t).toLocaleString(Qt.locale(), Locale.ShortFormat);
    }

    Component.onCompleted: load()

    Process {
        id: listP
        command: ["overdrive", "--json", "ssh", "list"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.list = env && env.data ? env.data : null;
            }
        }
    }

    Process {
        id: hostsP
        command: ["overdrive", "--json", "ssh", "hosts"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.hosts = env && env.data ? env.data : [];
            }
        }
    }

    Process {
        id: serverP
        command: ["overdrive", "--json", "ssh", "server"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.server = env && env.data ? env.data : null;
            }
        }
    }

    Process {
        id: authP
        command: ["overdrive", "--json", "ssh", "authorized"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.authorized = env && env.data ? env.data : [];
            }
        }
    }

    Process {
        id: githubP
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.busy = false;
                root.github = env && env.data && env.data.keys ? env.data : null;
                root.status = root.github ? "" : "GITHUB: " + root.errorsOf(env);
                root.statusBad = !root.github;
            }
        }
    }

    Process {
        id: bgP
        property string label: ""
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.busy = false;
                const ok = env && env.exit === 0;
                root.statusBad = !ok;
                root.status = bgP.label + (ok ? ": OK" : ": " + root.errorsOf(env));
                root.load();
            }
        }
    }

    IpcHandler {
        target: "sshpage"
        function reload(): void { root.load(); }
    }

    Timer {
        id: reloadLater
        interval: 4000
        onTriggered: root.load()
    }


    // ---- identities: one Host alias each
    SettingsSection {
        title: "IDENTITIES : " + (root.list ? root.list.aliases.length : 0)

        Repeater {
            model: root.list ? root.list.aliases : []

            SettingRow {
                id: alias

                required property var modelData
                readonly property var t: modelData.last_test

                label: Redact.mask(modelData.name.toUpperCase()) + (modelData.owned ? "" : "  // NOT MANAGED")
                description: Redact.mask(modelData.settings.user + "@" + modelData.settings.hostname + (modelData.settings.port !== 22 ? ":" + modelData.settings.port : "")) + "  //  " + (modelData.no_key_file ? "NO KEY FILE" : Redact.mask(modelData.settings.identity_files.join(", "))) + "\n" + (alias.t ? (alias.t.ok ? "Works" : "Failed") + " at the last test, " + root.ago(alias.t.time) + (alias.t.account ? " as " + Redact.mask(alias.t.account) : "") : "Not tested yet") + (modelData.repos.length ? "  //  used by " + modelData.repos.length + (modelData.repos.length === 1 ? " repository" : " repositories") : "") + (modelData.owned ? "" : "\nWritten by hand in " + modelData.file + ": ADOPT moves it into Overdrive's file.")

                Row {
                    spacing: 8

                    Button {
                        text: "TEST"
                        busy: bgP.running && bgP.label === "TEST " + alias.modelData.name
                        enabled: !root.busy
                        onClicked: root.background("TEST " + alias.modelData.name, ["ssh", "test", alias.modelData.name])
                    }

                    Button {
                        text: "COPY KEY"
                        busy: bgP.running && bgP.label === "COPY " + alias.modelData.name
                        enabled: !root.busy && !alias.modelData.no_key_file
                        onClicked: root.background("COPY " + alias.modelData.name, ["ssh", "copy", alias.modelData.name])
                    }

                    Button {
                        visible: !alias.modelData.owned
                        text: "ADOPT"
                        onClicked: root.inTerminal(["overdrive", "ssh", "adopt", alias.modelData.name])
                    }

                    Button {
                        visible: alias.modelData.owned
                        text: "REMOVE"
                        danger: true
                        onClicked: root.inTerminal(["overdrive", "ssh", "remove", alias.modelData.name])
                    }
                }
            }
        }

        SettingRow {
            label: "NEW IDENTITY"
            description: "A key and an alias for one account on a git host, tested before it is kept. Opens a terminal for the passphrase."

            Button {
                text: "SET UP"
                primary: root.list !== null && root.list.aliases.length === 0
                onClicked: root.inTerminal(["overdrive", "ssh", "setup"])
            }
        }

        // ---- key files
    }
    SettingsSection {
        title: "KEYS : " + (root.list ? root.list.keys.length : 0)

        Repeater {
            model: root.list ? root.list.keys : []

            SettingRow {
                id: key

                required property var modelData
                readonly property string alias: modelData.aliases.length ? modelData.aliases[0] : ""

                label: modelData.path.split("/").pop().toUpperCase()
                description: modelData.type + " " + modelData.bits + "  //  " + modelData.fingerprint + "\n" + ({ yes: "Passphrase set", no: "No passphrase" }[modelData.passphrase] || "Passphrase unknown") + (modelData.in_agent ? "  //  in the agent" : "") + (modelData.aliases.length ? "  //  " + Redact.mask(modelData.aliases.join(", ")) : "  //  no alias uses it") + (modelData.weakness ? "\nReplace it: " + modelData.weakness : "")

                Row {
                    spacing: 8

                    Button {
                        visible: key.alias !== ""
                        text: "PASSPHRASE"
                        onClicked: root.inTerminal(["overdrive", "ssh", "passphrase", key.alias])
                    }

                    Button {
                        visible: key.alias !== ""
                        text: "ROTATE"
                        onClicked: root.inTerminal(["overdrive", "ssh", "rotate", key.alias])
                    }
                }
            }
        }

        // ---- known hosts
    }
    SettingsSection {
        title: "KNOWN HOSTS : " + root.hosts.length

        Repeater {
            model: root.hosts

            SettingRow {
                id: host

                required property var modelData

                label: modelData.hashed ? "HASHED ENTRY (LINE " + modelData.line + ")" : Redact.mask(modelData.names.join(", "))
                description: modelData.type + "  //  " + modelData.fingerprint + "\n" + ({ published: "Matches the host's published key", pinned: "Pinned when you paired or confirmed it" }[modelData.trust] || "Not checked against a published or pinned key")

                Row {
                    spacing: 8

                    Button {
                        visible: !host.modelData.hashed
                        text: "VERIFY"
                        busy: bgP.running && bgP.label === "VERIFY " + host.modelData.name
                        enabled: !root.busy
                        onClicked: root.background("VERIFY " + host.modelData.name, ["ssh", "hosts", "verify", host.modelData.name])
                    }

                    Button {
                        visible: !host.modelData.hashed
                        text: "FORGET"
                        danger: true
                        onClicked: root.inTerminal(["overdrive", "ssh", "hosts", "forget", host.modelData.name])
                    }
                }
            }
        }

        // ---- keys on GitHub
    }
    SettingsSection {
        title: "KEYS ON GITHUB" + (root.github ? " : " + root.github.keys.length : "")

        SettingRow {
            label: root.github ? Redact.mask(root.github.account.toUpperCase()) : "GITHUB ACCOUNT"
            description: "The keys an account holds, which ones live on this machine, and when each was last used. Asks gh; leave the field empty for its active account."

            Row {
                spacing: 8

                Field {
                    id: account
                    width: 180
                    hint: "ACCOUNT (OPTIONAL)"
                }

                Button {
                    text: githubP.running ? "LOADING…" : "LOAD"
                    busy: githubP.running
                    enabled: !root.busy
                    onClicked: {
                        root.busy = true;
                        root.statusBad = false;
                        root.status = "READING THE KEYS ON GITHUB…";
                        githubP.command = ["overdrive", "--json", "ssh", "github", ...(account.text.trim() ? ["--account", account.text.trim()] : [])];
                        githubP.running = true;
                    }
                }
            }
        }

        Repeater {
            model: root.github ? root.github.keys : []

            SettingRow {
                id: gh

                required property var modelData

                label: Redact.mask(modelData.title.toUpperCase()) + "  // " + modelData.kind.toUpperCase()
                description: modelData.fingerprint + "\n" + (modelData.local ? "On this machine: " + Redact.mask(modelData.local.split("/").pop()) : "Not on this machine") + "  //  added " + root.ago(modelData.created_at) + (modelData.last_used ? ", last used " + root.ago(modelData.last_used) : ", never used")

                Button {
                    text: "REMOVE"
                    danger: true
                    onClicked: root.inTerminal(["overdrive", "ssh", "github", "remove", String(gh.modelData.id), "--account", root.github.account])
                }
            }
        }

        // ---- this machine
    }
    SettingsSection {
        title: "THIS MACHINE"

        SettingRow {
            label: !root.server ? "SERVER MODE" : root.server.installed ? "SERVER MODE : SSHD " + root.server.sshd.toUpperCase() : "SERVER MODE : OFF"
            description: !root.server ? "Reading…" : (root.server.installed ? (root.server.reachable ? "Reachable now, on a home network." : "Not reachable now: no home network is up.") : root.server.names_module ? "Names only: this machine finds others by name.local, nobody can log in." : "Turn on system/optional/mdns (names) or system/optional/sshd (server mode) on the MODULES page.") + (root.server.names_module ? "\nNames (.local): " + (root.server.mdns_names ? "on" : "off") : "") + (root.server.laptop && root.server.installed ? "\nThis is a laptop: server mode is meant for a machine that stays home." : "")

            Row {
                spacing: 8

                Button {
                    visible: root.server !== null && root.server.names_module && !root.server.mdns_names
                    text: "NAMES ON"
                    enabled: !root.busy
                    onClicked: root.background("NAMES ON", ["--yes", "ssh", "server", "names"])
                }

                Button {
                    visible: root.server !== null && root.server.installed
                    text: "CHECK SSHD"
                    enabled: !root.busy
                    onClicked: root.background("CHECK SSHD", ["ssh", "server", "check"])
                }

                Button {
                    visible: root.server !== null && root.server.installed
                    text: "ALLOW PAIRING"
                    primary: true
                    onClicked: root.inTerminal(["overdrive", "ssh", "pair", "--allow"])
                }
            }
        }

        Repeater {
            model: root.server && root.server.names_module ? root.server.networks : []

            SettingRow {
                id: net

                required property var modelData

                label: Redact.mask(modelData.name.toUpperCase()) + (modelData.home ? "  // HOME" : "")
                description: modelData.type + (modelData.device ? "  //  up on " + modelData.device : "")

                Button {
                    text: net.modelData.home ? "NOT HOME" : "MARK HOME"
                    enabled: !root.busy
                    onClicked: root.background(net.modelData.home ? "NOT HOME" : "MARK HOME", ["--yes", "ssh", "server", "home", net.modelData.home ? "remove" : "add", net.modelData.uuid])
                }
            }
        }

        SettingRow {
            label: "PAIR WITH A MACHINE"
            description: "Run ALLOW PAIRING on the other machine first, then give its name here (e.g. desk.local). Opens a terminal: you type the code and the number it shows."

            Row {
                spacing: 8

                Field {
                    id: peer
                    width: 180
                    hint: "HOST.LOCAL"
                }

                Button {
                    text: "PAIR"
                    enabled: peer.text.trim() !== ""
                    onClicked: {
                        root.inTerminal(["overdrive", "ssh", "pair", peer.text.trim()]);
                        peer.text = "";
                    }
                }
            }
        }
    }

    SettingsSection {
        title: "WHO MAY LOG IN HERE : " + root.authorized.length
        visible: root.authorized.length > 0

        Repeater {
            model: root.authorized

            SettingRow {
                id: auth

                required property var modelData

                label: modelData.device ? modelData.device.toUpperCase() : "YOUR OWN LINE " + modelData.line
                description: modelData.type + "  //  " + modelData.fingerprint + (modelData.device ? "  //  added " + modelData.added : "\nWritten by hand: edit authorized_keys yourself")

                Button {
                    visible: auth.modelData.device !== undefined && auth.modelData.device !== ""
                    text: "REVOKE"
                    danger: true
                    onClicked: root.inTerminal(["overdrive", "ssh", "revoke", auth.modelData.device])
                }
            }
        }
    }
}
