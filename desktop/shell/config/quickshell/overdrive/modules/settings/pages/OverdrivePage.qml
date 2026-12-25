// What this machine runs (ADR 0020): profile, modules with switches, extensions. Every change
// goes through the overdrive CLI, which plans, asks and writes the host file.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: hostP.running || modP.running || extP.running

    property var host: null
    property var modules: []
    property var extensions: []
    // module id -> wanted on/off, only where it differs from now
    property var pending: ({})
    // the CLI's plan for the pending changes
    property var review: null
    property string error: ""
    property bool planning: false
    readonly property bool busy: planning || Jobs.applying
    property string filter: ""
    // packages the last apply left behind (the CLI's removable); removing them is its own step, in a terminal
    property var leftover: []
    toast: error
    toastBad: true

    readonly property var pendingArgs: Object.keys(pending).sort().map(id => id + "=" + (pending[id] ? "on" : "off"))
    // an overdrive older than polkit installs sends no needs_terminal: any package then needs one
    readonly property bool needsRoot: review !== null && (review.needs_terminal === undefined ? review.packages_to_install.length > 0 || review.packages_no_longer_needed.length > 0 : review.needs_terminal !== "")

    readonly property var groups: {
        const order = [];
        const by = {};
        const rows = modules.filter(m => filter === "" || (m.id + " " + m.summary).toLowerCase().includes(filter.toLowerCase()));
        for (const m of rows) {
            const p = m.id.split("/");
            const name = m.origin ? "EXTENSION " + m.origin.toUpperCase() : (p.length > 2 ? p[0] + " " + p[1] : p[0]).toUpperCase();
            if (!by[name]) {
                by[name] = [];
                order.push(name);
            }
            by[name].push(m);
        }
        return order.map(n => ({ name: n, rows: by[n] }));
    }

    function load() {
        hostP.running = true;
        modP.running = true;
        extP.running = true;
    }

    // the CLI's --json envelope; questions and events come as single lines before it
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

    function wanted(m) {
        return m.id in pending ? pending[m.id] : m.state === "enabled";
    }

    function flip(m) {
        const p = Object.assign({}, pending);
        const now = m.state === "enabled";
        if (m.id in p)
            delete p[m.id];
        else
            p[m.id] = !now;
        pending = p;
        review = null;
    }

    function quote(s) {
        return "'" + String(s).replace(/'/g, "'\\''") + "'";
    }

    // commands that need a password or an answer run in a terminal; the page reloads when it ends
    // onSuccess names an IPC function below, called only when the command succeeds
    function inTerminal(args, onSuccess) {
        const ok = onSuccess ? " && qs -c overdrive ipc call overdrivepage " + onSuccess + " >/dev/null 2>&1" : "";
        Jobs.terminal(["sh", "-c", args.map(quote).join(" ") + ok + "; qs -c overdrive ipc call overdrivepage reload >/dev/null 2>&1; printf '\\npress enter to close'; read -r _"]);
    }

    IpcHandler {
        target: "overdrivepage"
        function reload(): void { root.load(); }
        function removed(): void { root.leftover = []; }
    }

    function startReview() {
        planning = true;
        error = "";
        planP.command = ["overdrive", "--json", "module", "set", ...pendingArgs, "--plan"];
        planP.running = true;
    }

    function apply() {
        if (needsRoot) {
            inTerminal(["overdrive", "module", "set", ...pendingArgs]);
            review = null;
            return;
        }
        error = "";
        Jobs.applyModules(["overdrive", "--json", "--yes", "module", "set", ...pendingArgs]);
    }

    Component.onCompleted: load()

    Process {
        id: hostP
        command: ["overdrive", "--json", "host", "show"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.host = env ? env.data : null;
                if (!root.host)
                    root.error = root.errorsOf(env);
            }
        }
    }

    Process {
        id: modP
        command: ["overdrive", "--json", "module", "list"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                if (!env || !env.data) {
                    root.error = "MODULES: " + root.errorsOf(env);
                    return;
                }
                root.modules = env.data;
                // drop the changes that have happened; cancelled or failed ones stay picked
                const left = {};
                for (const m of root.modules)
                    if (m.id in root.pending && root.pending[m.id] !== (m.state === "enabled"))
                        left[m.id] = root.pending[m.id];
                root.pending = left;
            }
        }
    }

    Process {
        id: extP
        command: ["overdrive", "--json", "extension", "list"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                if (!env || env.exit !== 0) {
                    root.fail("EXTENSIONS: " + (root.errorsOf(env) || "exit " + env.exit));
                    return;
                }
                root.extensions = env.data || [];
            }
        }
    }

    Process {
        id: planP
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.envelope(text);
                root.planning = false;
                if (env && env.data && env.data.changes) {
                    const d = env.data;
                    for (const k of ["changes", "turns_on", "turns_off", "packages_to_install", "packages_no_longer_needed", "packages_left_installed", "also", "aur"])
                        d[k] = d[k] || [];
                    d.plan = d.plan || { actions: [] };
                    root.review = d;
                } else {
                    root.review = null;
                    root.error = root.errorsOf(env);
                }
            }
        }
    }

    Connections {
        target: Jobs
        function onApplied(output) {
            Jobs.appliedSeen = true;
            const env = root.envelope(output);
            if (!env || env.exit !== 0)
                root.error = root.errorsOf(env) || "the apply stopped (exit " + (env ? env.exit : "?") + ")";
            else
                root.leftover = env.data && env.data.removable ? env.data.removable : [];
            root.review = null;
            root.load();
        }
    }

    Timer {
        id: reloadLater
        interval: 800
        onTriggered: root.load()
    }

    // the host file decides what is on: reload when anything changes it (this page, a terminal, an editor)
    FileView {
        path: (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/overdrive/host.toml"
        watchChanges: true
        onFileChanged: reloadLater.restart()
    }

    // ---- this machine
    SettingsSection {
        title: "THIS MACHINE"

        SettingRow {
            label: root.host ? "PROFILE  " + root.host.profile.toUpperCase() : "PROFILE"
            description: root.host ? root.host.mode.toUpperCase() + " MODE  //  " + root.host.hardware.gpu.join(" + ").toUpperCase() + " · " + (root.host.hardware.chassis || "?").toUpperCase() + " · " + Redact.mask((root.host.hardware.vendor || "?").toUpperCase()) + (root.host.hardware_detected ? "  (DETECTED)" : "  (FROM THE HOST FILE)") + "\nHardware is edited by hand in " + root.host.file : "Reading the host file…"

            Button {
                text: "REFRESH"
                enabled: !root.busy
                onClicked: root.load()
            }
        }

        // ---- pending changes and their review
        SettingRow {
            visible: root.pendingArgs.length > 0
            label: root.pendingArgs.length + (root.pendingArgs.length === 1 ? " CHANGE" : " CHANGES")
            description: root.review === null ? root.pendingArgs.join("   ") : root.review.changes.join("\n") + (root.review.turns_on.length ? "\nTurns on: " + root.review.turns_on.join(", ") : "") + (root.review.turns_off.length ? "\nTurns off: " + root.review.turns_off.join(", ") : "") + (root.review.packages_to_install.length ? "\nInstalls: " + root.review.packages_to_install.join(" ") : "") + (root.review.packages_no_longer_needed.length ? "\nNo longer needed (removing them is a separate step after the apply): " + root.review.packages_no_longer_needed.join(" ") : "") + (root.review.packages_left_installed.length ? "\nStays installed (you installed it; remove with pacman if you like): " + root.review.packages_left_installed.join(" ") : "") + (root.review.also.length ? "\nAlso writes: " + root.review.also.join("  ") : "") + (root.review.aur.length ? "\nNot installed from here (AUR): run paru -S " + root.review.aur.join(" ") + " in a terminal" : "") + "\n" + ((root.review.plan.actions || []).filter(a => a.op !== "keep").length + root.review.also.length) + " files change" + (root.needsRoot ? "\n" + (root.review.needs_terminal || "Packages need your password") + ": APPLY opens a terminal." : root.review.installs_packages ? "\nInstalling the packages asks for your password; the snapshots around it may ask too." : "")

            Row {
                spacing: 8

                Button {
                    text: "DISCARD"
                    enabled: !root.busy
                    onClicked: {
                        root.pending = {};
                        root.review = null;
                    }
                }

                Button {
                    visible: root.review === null
                    text: root.busy ? "PLANNING…" : "REVIEW"
                    busy: planP.running
                    primary: true
                    enabled: !root.busy
                    onClicked: root.startReview()
                }

                Button {
                    visible: root.review !== null
                    text: root.busy ? "APPLYING…" : "APPLY"
                    busy: Jobs.applying
                    primary: true
                    enabled: !root.busy
                    onClicked: root.apply()
                }
            }
        }

        SettingRow {
            visible: root.leftover.length > 0
            label: "NO LONGER NEEDED"
            description: root.leftover.join(" ") + "\nREMOVE opens a terminal: pacman lists what goes with them and asks."

            Row {
                spacing: 8

                Button {
                    text: "KEEP"
                    onClicked: root.leftover = []
                }

                Button {
                    text: "REMOVE"
                    danger: true
                    enabled: !root.busy
                    onClicked: root.inTerminal(["sudo", "pacman", "-Rns", ...root.leftover], "removed")
                }
            }
        }

        // ---- modules
    }
    SettingsSection {
        title: "MODULES : " + root.modules.filter(m => m.state === "enabled").length + " ON"

        Field {
            width: parent.width
            hint: "FILTER MODULES"
            onTextChanged: root.filter = text
        }

        Repeater {
            model: root.groups

            Column {
                id: group

                required property var modelData

                width: parent.width
                spacing: 0

                Note { text: group.modelData.name }

                Repeater {
                    model: group.modelData.rows

                    SettingRow {
                        id: row

                        required property var modelData
                        readonly property bool filtered: modelData.state === "filtered"
                        readonly property bool changed: modelData.id in root.pending
                        // an essential module has no switch while on; one a host file turned off can come back
                        readonly property bool locked: modelData.essential === true && modelData.state === "enabled"

                        label: modelData.id.split("/").pop().toUpperCase() + (changed ? (root.pending[modelData.id] ? "  // TURNS ON" : "  // TURNS OFF") : "")
                        description: modelData.summary + "\n" + modelData.id + (filtered ? "  //  NOT FOR THIS MACHINE: " + modelData.reason : "") + (modelData.state === "disabled" ? "  //  OFF IN THE HOST FILE" : "") + (modelData.required_by.length ? "  //  NEEDED BY " + modelData.required_by.join(", ") : "")

                        Toggle {
                            visible: !row.locked
                            on: root.wanted(row.modelData)
                            opacity: row.filtered ? 0.35 : 1
                            onToggled: if (!row.filtered && !root.busy) root.flip(row.modelData)
                        }
                        Txt {
                            visible: row.locked
                            role: "label"
                            color: Theme.accent
                            text: "ESSENTIAL"
                        }
                    }
                }
            }
        }

        // ---- extensions
    }
    SettingsSection {
        title: "EXTENSIONS : " + root.extensions.length

        Repeater {
            model: root.extensions

            SettingRow {
                id: ext

                required property var modelData

                label: modelData.name.toUpperCase()
                description: Redact.mask(modelData.path) + "\n" + (modelData.cloned ? modelData.modules.length + " modules" + (modelData.incoming > 0 ? "  //  " + modelData.incoming + " incoming (update to pull)" : "") : "not cloned yet")

                Button {
                    text: "REMOVE"
                    danger: true
                    enabled: !root.busy
                    onClicked: root.inTerminal(["overdrive", "extension", "remove", ext.modelData.name])
                }
            }
        }

        SettingRow {
            label: "ADD AN EXTENSION"
            description: "A git repository of your own modules. Opens a terminal: it may set up an SSH key first."

            Row {
                spacing: 8

                Field {
                    id: url
                    width: 260
                    hint: "GIT URL"
                }

                Button {
                    text: "ADD"
                    enabled: url.text.trim() !== "" && !root.busy
                    onClicked: {
                        root.inTerminal(["overdrive", "extension", "add", url.text.trim()]);
                        url.text = "";
                    }
                }
            }
        }
    }
}
