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
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "It reads the project and can search the web, but changes nothing. It uses the project's account." }
        Flow {
            width: parent.width
            spacing: Tokens.s4
            Repeater {
                model: Agents.projects
                Button {
                    required property var modelData
                    text: Redact.mask(modelData.name.toUpperCase())
                    enabled: modelData.account !== ""
                    onClicked: Chats.start(modelData.path)
                }
            }
        }
    }

    SettingsSection {
        title: "HOW IT WORKS"
        Repeater {
            model: ["It opens in a terminal, and is listed under CHATS once you have asked something", "Close it whenever you like. OPEN CHAT goes on where you left it", "To get something built, say in the chat: make it a task"]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
    }
}
