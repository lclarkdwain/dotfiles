// Add a project: pick a repository, then the account it uses. The one the rules point to is marked,
// and nothing is added before the user says which.
import QtQuick
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: whichP.running || Agents.changing
    toast: Agents.said
    toastBad: Agents.saidBad
    inForm: Agents.asked !== null || chosen !== ""
    leaveText: "GO BACK"
    function leaveForm() {
        if (Agents.asked !== null)
            Agents.answer(false);
        else
            chosen = "";
    }
    Component.onCompleted: Projects.refresh()
    Component.onDestruction: { Agents.said = ""; Agents.asked = null; }

    property string chosen: ""
    // what `agent which` says about it
    property var which: null

    readonly property string query: find.text.trim()
    readonly property var found: {
        const q = query.toLowerCase(), added = Agents.projects.map(p => p.path);
        return Projects.list.filter(p => p.of === "" && !added.includes(p.short) && p.short.toLowerCase().includes(q)).slice(0, 12);
    }

    function choose(path) {
        which = null;
        chosen = path;
        whichP.command = ["overdrive", "--json", "agent", "which", path];
        whichP.running = true;
    }

    Process {
        id: whichP
        stdout: StdioCollector {
            onStreamFinished: {
                // it exits 1 when no rule gives an account, which is an answer here
                const env = Agents.parse(text);
                root.which = env ? env.data : null;
                if (!root.which) {
                    root.fail(Agents.errorsOf(env));
                    root.chosen = "";
                }
            }
        }
    }

    AgentAsk {}

    SettingsSection {
        title: "ADD AN ACCOUNT FIRST"
        visible: Agents.config !== null && Agents.accounts.length === 0
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "A project uses one of your agent accounts, and there are none yet." }
        Button { text: "AGENT ACCOUNTS"; primary: true; onClicked: Agents.page = "accounts" }
    }

    SettingsSection {
        title: "WHICH PROJECT"
        visible: root.chosen === "" && Agents.accounts.length > 0

        Field {
            id: find
            width: parent.width
            secret: true
            hint: "FIND ONE, OR TYPE ITS FOLDER"
            onAccepted: {
                if (/^[~\/]/.test(root.query))
                    root.choose(root.query);
                else if (root.found.length === 1)
                    root.choose(root.found[0].short);
            }
        }
        SettingRow {
            visible: /^[~\/]/.test(root.query)
            label: "THIS FOLDER"
            description: Redact.mask(root.query)
            Button { text: "CHOOSE"; primary: true; onClicked: root.choose(root.query) }
        }
        Repeater {
            model: root.found
            SettingRow {
                required property var modelData
                label: Redact.mask(modelData.name)
                description: Redact.mask(modelData.short)
                Button { text: "CHOOSE"; onClicked: root.choose(modelData.short) }
            }
        }
        Note { visible: root.found.length === 0; text: root.query === "" ? "NO OTHER REPOSITORIES FOUND. TYPE A FOLDER ABOVE" : "NOTHING MATCHES. A FOLDER STARTS WITH ~/ OR /" }
    }

    SettingsSection {
        title: "WHICH ACCOUNT"
        visible: root.chosen !== "" && Agents.asked === null
        headerRight: Button { text: "OTHER PROJECT"; onClicked: root.chosen = "" }

        Txt { color: Theme.bright; text: Redact.mask(root.chosen) }
        Txt {
            width: parent.width
            visible: root.which !== null && !root.which.account
            wrapMode: Text.Wrap
            text: "Overdrive can't tell which account this belongs to, so it's your choice."
        }
        Repeater {
            model: root.which ? Agents.accounts : []
            SettingRow {
                id: pick
                required property string modelData
                readonly property bool suggested: root.which.account === modelData
                label: modelData.toUpperCase()
                description: (root.which.clues || []).filter(c => c.account === modelData).map(c => Redact.mask(c.why)).join("\n") || "Nothing points to this one"
                Row {
                    spacing: Tokens.s4
                    Chip { visible: pick.suggested; anchors.verticalCenter: parent.verticalCenter; text: "SUGGESTED"; tone: "on" }
                    Button {
                        text: "ADD WITH " + pick.modelData.toUpperCase()
                        primary: pick.suggested
                        enabled: !Agents.changing
                        // the suggested one is left to the folder, so it keeps following it
                        onClicked: Agents.change(["project", "add", root.chosen, ...(pick.suggested ? [] : ["--account", pick.modelData])],
                            "project:" + (root.which.project || root.chosen), false)
                    }
                }
            }
        }
        Note { text: "THIS ONLY ADDS A LINE TO YOUR SETTINGS. THE PROJECT ITSELF IS NOT TOUCHED" }
    }
}
