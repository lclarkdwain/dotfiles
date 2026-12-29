// A new chat: about a project, or about anything on an account the user picks. Each button opens one
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    Component.onCompleted: Agents.load()

    SettingsSection {
        title: "ABOUT ANYTHING"
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "Claude as usual, without a project. Pick the account it uses." }
        Repeater {
            model: Agents.accounts.filter(a => Agents.config.accounts[a].claude)
            Row {
                id: row
                required property string modelData
                readonly property var limits: Agents.limits(modelData)
                spacing: Tokens.s5
                Button { text: row.modelData.toUpperCase(); onClicked: Chats.startOn(row.modelData) }
                Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; color: row.limits.high ? Theme.warn : Theme.muted; text: row.limits.text }
            }
        }
    }

    SettingsSection {
        visible: Agents.projects.length > 0
        title: "ABOUT A PROJECT"
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "ASK ONLY reads the project and searches the web, but changes nothing. CLAUDE AS USUAL can change its files, right where you work." }
        Repeater {
            model: Agents.projects
            SettingRow {
                id: about
                required property var modelData
                label: Redact.mask(modelData.name.toUpperCase())
                description: modelData.account ? modelData.account.toUpperCase() + " ACCOUNT" : "No account yet. Pick one in its settings."
                Row {
                    spacing: Tokens.s3
                    Button { text: "ASK ONLY"; enabled: about.modelData.account !== ""; onClicked: Chats.start(about.modelData.path, false) }
                    Button { text: "CLAUDE AS USUAL"; enabled: about.modelData.account !== ""; onClicked: Chats.start(about.modelData.path, true) }
                }
            }
        }
    }

    SettingsSection {
        title: "HOW IT WORKS"
        Repeater {
            model: ["It opens in a terminal, and is listed under CHATS once you have asked something", "Close it whenever you like. OPEN CHAT goes on where you left it", "It can build things itself, unless you picked ASK ONLY", "A chat about a project can go on in a copy of its own: press MAKE IT WORK on its page. Without a project, ask in the chat for a handover"]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
    }
}
