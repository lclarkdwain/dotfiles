// Accounts (ADR 0015): the git identity commits use, and a summary of SSH keys that leads to the
// SSH page. It reads and writes only through `overdrive git identity` and `overdrive ssh list`.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: idP.running || sshP.running

    property var identity: null
    property var ssh: null
    property bool sshFailed: false
    property string status: ""
    property bool statusBad: false
    property bool busy: false
    toast: status
    toastBad: statusBad

    readonly property string localFile: "$XDG_CONFIG_HOME/git/config.local"
    readonly property bool hasLocal: identity !== null && (identity.name.from === localFile || identity.email.from === localFile)
    readonly property bool edited: identity !== null && (name.text.trim() !== identity.name.value || email.text.trim() !== identity.email.value)
    readonly property var aliases: identity ? Object.keys(identity.identities || {}).sort() : []

    function load() {
        idP.running = true;
        sshP.running = true;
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
        return (env.messages || []).filter(m => m.level === "error").map(m => m.text).join("\n");
    }

    function show(data) {
        identity = data;
        name.text = data.name.value;
        email.text = data.email.value;
    }

    function source(v) {
        return v.from === "" ? "UNSET" : "FROM " + v.from;
    }

    inForm: edited && !busy
    function leaveForm() {
        show(identity);
    }

    // an emptied field is not a value: git keeps the current one
    function save() {
        const args = ["overdrive", "--json", "git", "identity"];
        if (name.text.trim() !== "" && name.text.trim() !== identity.name.value)
            args.push("--name", name.text.trim());
        if (email.text.trim() !== "" && email.text.trim() !== identity.email.value)
            args.push("--email", email.text.trim());
        if (args.length === 4) {
            show(identity);
            status = "Nothing to save: an empty field keeps its current value";
            statusBad = false;
            return;
        }
        run(args, "Saved to " + localFile);
    }

    function run(args, done) {
        busy = true;
        status = "";
        writeP.done = done;
        writeP.command = args;
        writeP.running = true;
    }

    Component.onCompleted: load()

    Process {
        id: idP
        command: ["overdrive", "--json", "git", "identity"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                if (env && env.data && env.data.name)
                    root.show(env.data);
                else {
                    root.status = root.errorsOf(env);
                    root.statusBad = true;
                }
            }
        }
    }

    Process {
        id: sshP
        command: ["overdrive", "--json", "ssh", "list"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.ssh = env && env.data ? env.data : null;
                root.sshFailed = root.ssh === null;
                if (root.sshFailed)
                    root.fail("SSH KEYS: " + (root.errorsOf(env) || "exit " + env.exit));
            }
        }
    }

    Process {
        id: writeP
        property string done: ""
        // a run that never starts or prints nothing must not leave the buttons disabled
        onRunningChanged: if (!running) root.busy = false
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.busy = false;
                if (env && env.exit === 0 && env.data && env.data.name) {
                    root.show(env.data);
                    root.status = writeP.done;
                    root.statusBad = false;
                } else {
                    root.status = root.errorsOf(env) || "overdrive git identity stopped (exit " + (env ? env.exit : "?") + ")";
                    root.statusBad = true;
                }
            }
        }
    }

    // ---- git identity
    SettingsSection {
        title: "GIT IDENTITY"

        Note {
            width: parent.width
            wrapMode: Text.Wrap
            text: "THE NAME AND EMAIL YOUR COMMITS CARRY. SAVING WRITES THIS MACHINE'S CONFIG.LOCAL, WHICH OVERRIDES AN EXTENSION'S."
        }

        SettingRow {
            label: "NAME"
            description: root.identity ? root.source(root.identity.name) : "Reading git's settings…"

            Field {
                id: name
                width: 280
                secret: true
                hint: "YOUR NAME"
                onAccepted: if (root.edited && !root.busy) root.save()
            }
        }

        SettingRow {
            label: "EMAIL"
            description: root.identity ? root.source(root.identity.email) : ""

            Field {
                id: email
                width: 280
                secret: true
                hint: "YOU@EXAMPLE.COM"
                onAccepted: if (root.edited && !root.busy) root.save()
            }
        }

        SettingRow {
            visible: root.edited || root.hasLocal
            label: root.edited ? "UNSAVED CHANGES" : "THIS MACHINE'S OVERRIDE"
            description: root.edited ? "An emptied field keeps its current value." : "RESET removes them from config.local, so the extension's or git's own values apply again."

            Row {
                spacing: 8

                Button {
                    visible: root.edited
                    text: "DISCARD"
                    enabled: !root.busy
                    onClicked: root.show(root.identity)
                }

                Button {
                confirm: true
                    visible: !root.edited
                    text: "RESET"
                    danger: true
                    enabled: !root.busy
                    onClicked: root.run(["overdrive", "--json", "git", "identity", "--reset"], "Removed from " + root.localFile)
                }

                Button {
                    visible: root.edited
                    text: root.busy ? "SAVING…" : "SAVE"
                    busy: root.busy
                    primary: true
                    enabled: !root.busy
                    onClicked: root.save()
                }
            }
        }

        Repeater {
            model: root.aliases

            SettingRow {
                required property string modelData

                label: "THROUGH " + Redact.mask(modelData.toUpperCase())
                description: Redact.mask(root.identity.identities[modelData]) + "  //  the email for remotes reached through this SSH alias"
            }
        }

        // ---- ssh keys
    }
    SettingsSection {
        title: "SSH KEYS"

        SettingRow {
            label: root.ssh === null ? "SSH" : root.ssh.keys.length === 0 ? "NO SSH KEYS" : root.ssh.keys.length + (root.ssh.keys.length === 1 ? " KEY" : " KEYS") + "  ·  " + root.ssh.aliases.length + (root.ssh.aliases.length === 1 ? " IDENTITY" : " IDENTITIES")
            description: root.sshFailed ? "Could not read your SSH setup; open the SSH page for more." : root.ssh === null ? "Reading your SSH setup…" : root.ssh.keys.length === 0 ? "Most people never need one: a private repository asks for it when it does." : "Identities, keys, known hosts and this machine's server mode are on the SSH page."

            Button {
                text: root.ssh !== null && root.ssh.keys.length === 0 ? "CREATE ONE" : "OPEN SSH"
                primary: root.ssh !== null && root.ssh.keys.length === 0
                onClicked: Quickshell.execDetached(["qs", "-c", "overdrive", "ipc", "call", "system", "page", "SSH"])
            }
        }

        SettingRow {
            label: "REFRESH"
            description: root.edited ? "Save or discard the changes above first." : "Read the identity and keys again, after changing them in a terminal."

            Button {
                text: "REFRESH"
                enabled: !root.busy && !root.edited
                onClicked: root.load()
            }
        }
    }
}
