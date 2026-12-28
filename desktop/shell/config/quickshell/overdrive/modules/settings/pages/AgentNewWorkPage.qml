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
                Button { text: "START"; primary: enabled; enabled: about.modelData.account !== ""; onClicked: Chats.work(about.modelData.path) }
            }
        }
    }
    SettingsSection {
        title: "HOW IT WORKS"
        Repeater {
            model: ["A chat opens in a terminal. Say what you want, or just ask", "Before it changes files, the agent makes its own copy of the project. Yours stays as it is", "For bigger things it suggests a goal, which you accept here", "Close the terminal whenever you like. It goes on, and tells you when it needs you", "Nothing is merged or sent without you", "To go on in a worktree you already have, pick it under WORKTREES on the project's page"]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
    }
}
