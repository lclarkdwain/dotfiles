// Agent accounts (ADR 0025): the logins coding agents use, and which folders belong to which
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: Agents.loading || Agents.changing
    toast: Agents.said || Agents.error
    toastBad: Agents.said ? Agents.saidBad : true
    inForm: Agents.asked !== null
    leaveText: "GO BACK"
    function leaveForm() { Agents.answer(false); }
    Component.onCompleted: Agents.load()
    Component.onDestruction: { Agents.said = ""; Agents.asked = null; }

    function count(n, what) {
        return n + " " + what + (n === 1 ? "" : "S");
    }

    AgentAsk {}

    SettingsSection {
        title: "AGENT ACCOUNTS"

        Repeater {
            model: Agents.accounts

            Column {
                id: row
                required property string modelData
                readonly property var it: Agents.config.accounts[modelData] ?? {}
                readonly property int folders: Agents.folders.filter(f => f.account === modelData).length
                readonly property int projects: Agents.projects.filter(p => p.account === modelData).length
                readonly property var limits: Agents.limits(modelData)
                width: parent.width
                spacing: Tokens.s3

                SettingRow {
                    label: row.modelData.toUpperCase()
                    description: [row.it.claude || "no Claude Code login", ...(row.it.git || []).map(g => Redact.mask(g))].join("   ·   ")

                    Row {
                        spacing: Tokens.s4
                        Rectangle {
                            visible: !!row.it.color
                            anchors.verticalCenter: parent.verticalCenter
                            width: Tokens.px(10); height: width
                            color: row.it.color || "transparent"
                        }
                        Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.count(row.folders, "FOLDER") + "  ·  " + root.count(row.projects, "PROJECT") }
                        Button { text: "OPEN CLAUDE"; enabled: !!row.it.claude; onClicked: Agents.claude(row.modelData, "") }
                        Button {
                            visible: row.folders + row.projects === 0
                            text: "FORGET"
                            danger: true
                            confirm: true
                            enabled: !Agents.changing
                            onClicked: Agents.change(["account", "remove", row.modelData], "", false)
                        }
                    }
                }
                Repeater {
                    model: row.limits.windows
                    LimitBar { required property var modelData; how: modelData; label: modelData.name; barWidth: Tokens.px(180) }
                }
                Txt { visible: text !== ""; role: "caption"; text: row.limits.seen || row.limits.text }
            }
        }

        Txt { visible: Agents.config !== null && Agents.accounts.length === 0; text: "No accounts yet. Add the first one below." }
        Note { width: parent.width; wrapMode: Text.Wrap; text: "SIGN-IN STAYS WITH CLAUDE CODE. OVERDRIVE NEVER OPENS THE LOGIN FILE." }
    }

    SettingsSection {
        title: "WHERE YOUR PROJECTS LIVE"
        visible: Agents.accounts.length > 0

        Repeater {
            model: Agents.folders

            SettingRow {
                id: place
                required property var modelData
                label: Redact.mask(modelData.path)

                Row {
                    spacing: Tokens.s3
                    Repeater {
                        model: Agents.accounts
                        Button {
                            required property string modelData
                            text: modelData.toUpperCase()
                            primary: place.modelData.account === modelData
                            enabled: !Agents.changing
                            onClicked: if (!primary)
                                Agents.change(["folder", "add", place.modelData.path, modelData], "", false)
                        }
                    }
                    Button {
                        text: "REMOVE"
                        danger: true
                        confirm: true
                        enabled: !Agents.changing
                        onClicked: Agents.change(["folder", "remove", place.modelData.path], "", false)
                    }
                }
            }
        }

        SettingRow {
            label: "ADD A FOLDER"
            description: "Every project in it uses that account, unless you set another one."

            Row {
                spacing: Tokens.s3
                Field { id: folder; width: Tokens.px(240); secret: true; hint: "~/CODE/COMPANY" }
                Repeater {
                    model: Agents.accounts
                    Button {
                        required property string modelData
                        text: "+ " + modelData.toUpperCase()
                        enabled: folder.text.trim() !== "" && !Agents.changing
                        onClicked: Agents.change(["folder", "add", folder.text.trim(), modelData], "", false)
                    }
                }
            }
        }
    }

    SettingsSection {
        title: "ADD AN ACCOUNT"

        SettingRow {
            label: "NAME"
            description: "Lower-case letters and digits, such as work."
            Field { id: name; width: Tokens.px(300); hint: "WORK" }
        }
        SettingRow {
            label: "CLAUDE CODE FOLDER"
            description: "One you already use, such as ~/.claude. Leave it empty to start a new one."
            Field { id: login; width: Tokens.px(300); hint: "EMPTY MAKES A NEW ONE" }
        }
        Button {
            text: "ADD ACCOUNT"
            primary: enabled
            enabled: name.text.trim() !== "" && !Agents.changing
            onClicked: Agents.change(["account", "add", name.text.trim(), ...(login.text.trim() ? ["--claude", login.text.trim()] : [])], "", false)
        }
    }
}
