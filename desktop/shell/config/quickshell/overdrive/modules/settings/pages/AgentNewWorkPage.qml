// New work: Claude in a project, which makes its own task and shows here what it does (ADR 0027)
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    Component.onCompleted: Agents.load()

    SettingsSection {
        visible: Agents.config !== null && Agents.projects.length === 0
        title: "ADD A PROJECT FIRST"
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "Work belongs to a project, which says which account it uses." }
        Button { text: "ADD PROJECT"; primary: true; onClicked: Agents.page = "add" }
    }
    SettingsSection {
        visible: Agents.projects.length > 0
        title: "IN WHICH PROJECT?"
        Repeater {
            model: Agents.projects
            SettingRow {
                id: about
                required property var modelData
                readonly property var limits: Agents.limits(modelData.account)
                label: Redact.mask(modelData.name.toUpperCase())
                description: modelData.account ? modelData.account.toUpperCase() + " ACCOUNT" + (limits.high ? "   ·   " + limits.text : "") : "No account yet. Pick one in its settings."
                Row {
                    spacing: Tokens.s3
                    Button { text: "AS A LEAD"; enabled: about.modelData.account !== ""; onClicked: Chats.work(about.modelData.path, "", true) }
                    Button { text: "START"; primary: enabled; enabled: about.modelData.account !== ""; onClicked: Chats.work(about.modelData.path) }
                }
            }
        }
        Txt { width: parent.width; wrapMode: Text.Wrap; role: "caption"; text: "A LEAD PLANS, STARTS AN AGENT FOR EACH PART AND BUILDS NOTHING ITSELF. FOR SOMETHING WITH SEVERAL PARTS" }
    }
    SettingsSection {
        visible: Agents.projects.length > 0
        title: "WHICH MODEL THINKS"
        Repeater {
            model: [
                { kind: "lead", label: "A LEAD", about: "It plans and answers the others. By default the model of its account" },
                { kind: "builder", label: "AN AGENT A LEAD STARTS", about: "It builds one part. By default opus, which uses less of your plan than the strongest", account: true },
                { kind: "reviewer", label: "A REVIEWER", about: "It looks at a task with fresh eyes. By default the model of its account" }
            ]
            SettingRow {
                id: kind
                required property var modelData
                readonly property string now: Agents.config?.models?.[modelData.kind] ?? ""
                readonly property var picks: [{ name: "DEFAULT", value: "" }, ...(modelData.account ? [{ name: "ACCOUNT'S", value: "account" }] : []), { name: "OPUS", value: "opus" }, { name: "SONNET", value: "sonnet" }, { name: "HAIKU", value: "haiku" }]
                label: modelData.label
                description: modelData.about + (picks.some(p => p.value === now) ? "" : ". Set to " + now + " on the command line") + ". Counts from its next start or turn"
                Row {
                    spacing: Tokens.s2
                    Repeater {
                        model: kind.picks
                        Button {
                            required property var modelData
                            text: modelData.name
                            primary: kind.now === modelData.value
                            enabled: !Agents.changing
                            onClicked: if (kind.now !== modelData.value) Agents.change(["work", "model", kind.modelData.kind, modelData.value || "default"], "", false)
                        }
                    }
                }
            }
        }
        Txt { width: parent.width; wrapMode: Text.Wrap; role: "caption"; text: "A WORK YOU START YOURSELF USES THE MODEL OF ITS ACCOUNT, AS A CHAT IN A TERMINAL DOES" }
    }
    SettingsSection {
        title: "HOW IT WORKS"
        Repeater {
            model: ["A chat opens in a terminal. Say what you want, or just ask", "Before it changes files, the agent makes its own copy of the project. Yours stays as it is", "For bigger things it suggests a goal, which you accept here", "Close the terminal whenever you like. It goes on, and tells you when it needs you", "Nothing is merged or sent without you", "To go on in a worktree you already have, pick it under WORKTREES on the project's page"]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
    }
}
