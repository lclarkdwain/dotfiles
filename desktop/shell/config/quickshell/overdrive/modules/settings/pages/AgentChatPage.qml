// One chat: open it again, make a task of what it settled, or put it away
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property var chat: Chats.find(Agents.page.replace(/^chat:/, ""))
    readonly property string task: chat?.task ?? ""
    readonly property var started: Chats.started(chat)
    readonly property string can: !chat?.repo ? "" : chat.edits ? " It can change the project's files." : " It can read the project, but not change it."
    toast: Chats.error
    toastBad: true
    Component.onCompleted: Chats.load()

    SettingsSection {
        title: root.chat?.away ? "PUT AWAY" : Chats.doing(root.chat) || (root.chat?.open ? "OPEN IN A TERMINAL" : "CHAT")
        headerRight: Txt { role: "caption"; text: (root.chat?.account ?? "").toUpperCase() + "   " + Agents.ago(root.chat?.used ?? "") }

        Txt {
            width: parent.width
            wrapMode: Text.Wrap
            text: root.chat?.open ? "Go on in its terminal. You can close that: the chat keeps working." + root.can : root.chat?.state === "working" ? "It works in the background. Open it to watch." + root.can : root.chat?.state ? "It wants to do something and asks you first. Open it to answer." : "It goes on where you left it." + root.can
        }
        Flow {
            width: parent.width
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { visible: !root.chat?.open; text: "OPEN CHAT"; primary: root.task === ""; onClicked: Chats.resume(root.chat.id) }
            Button {
                visible: !!root.chat && !root.chat.away && !root.chat.state
                text: "PUT AWAY"
                onClicked: {
                    const to = root.chat.project;
                    Chats.putAway(root.chat.id);
                    Agents.page = to ? "project:" + to : "newchat";
                }
            }
        }
    }

    SettingsSection {
        title: root.started ? "TASK STARTED" : root.task ? "THE TASK IT WROTE" : "WANT SOMETHING BUILT?"
        Txt {
            width: parent.width
            wrapMode: Text.Wrap
            color: root.task ? Theme.bright : Theme.fg
            text: root.task ? Redact.mask(Tasks.plain(root.task)) : "Say in the chat: make it a task. It then writes down what you settled, and it shows here."
        }
        Row {
            visible: root.task !== ""
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { visible: root.started !== null; text: "OPEN TASK"; primary: true; onClicked: Agents.page = "task:" + root.started.id }
            Button { visible: root.started === null; text: "MAKE IT A TASK…"; primary: true; enabled: root.can === "" || !!root.chat.project; onClicked: Chats.makeTask(root.chat) }
            Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.started ? Tasks.say(root.started) : root.can === "" ? (root.chat?.for ? "FOR " + Redact.mask(root.chat.for.split("/").pop().toUpperCase()) + ". YOU CAN STILL CHANGE IT" : "YOU PICK ITS PROJECT NEXT") : root.chat.project ? "YOU CAN CHANGE IT BEFORE IT STARTS" : "ITS PROJECT IS NOT IN OVERDRIVE ANY MORE" }
        }
    }

    SettingsSection {
        id: made
        readonly property var them: (root.chat?.tasks ?? []).map(id => Tasks.find(id)).filter(t => t !== null)
        visible: them.length > 0
        title: "TASKS FROM THIS CHAT"
        spacing: 0
        headerRight: Txt { role: "caption"; text: String(made.them.length) }
        Repeater { model: made.them; TaskRow {} }
    }
}
