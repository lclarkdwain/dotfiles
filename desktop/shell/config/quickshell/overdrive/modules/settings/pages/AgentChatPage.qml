// One chat: open it again, make it a piece of work, or put it away
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property var chat: Chats.find(Agents.page.replace(/^chat:/, ""))
    readonly property string task: chat?.task ?? ""
    readonly property var follows: Chats.follows(chat)
    property string picked: ""
    readonly property string target: picked || chat?.for || ""
    readonly property string busy: Tasks.busy[Agents.page] ?? ""
    // why it cannot become work now
    readonly property string hold: !chat?.project ? "ITS PROJECT IS NOT IN OVERDRIVE ANY MORE" : chat.open ? "CLOSE ITS TERMINAL FIRST" : Chats.busy(chat) ? "WAIT UNTIL IT HAS ANSWERED"
        : open.length > 1 && !taken ? "PICK WHICH TASK COMES ALONG" : ["working", "needs permission", "in review"].includes(taken?.state) ? "SOMEBODY STILL WORKS ON THAT TASK" : ["starting", "not started"].includes(taken?.state) ? "THAT TASK IS NOT SET UP YET" : ""
    // open tasks it started, of which one comes along when it becomes work
    readonly property var open: (chat?.repo ? chat.tasks ?? [] : []).map(id => Tasks.find(id)).filter(t => t && !t.closed && !Tasks.merged(t) && t.pull_request_state !== "closed")
    readonly property var taken: open.length === 1 ? open[0] : open.find(t => t.id === picked) ?? null
    readonly property string can: !chat?.repo ? "" : chat.edits ? " It can change the project's files." : " It can read the project, but not change it."
    toast: Tasks.ended[key]?.text ?? Chats.error
    toastBad: Tasks.ended[key]?.bad ?? true
    // the page's name when it opened: it changes before the page goes
    property string key: ""
    Component.onCompleted: { key = Agents.page; Chats.load(); }
    Component.onDestruction: if (!Tasks.busy[key]) Tasks.set("ended", key, null)

    SettingsSection {
        sign: root.chat?.needs_you ? Theme.head : Theme.accent
        title: root.chat?.away ? "PUT AWAY" : Chats.doing(root.chat) || (root.chat?.open ? "OPEN IN A TERMINAL" : "CHAT")
        headerRight: Txt { role: "caption"; text: (root.chat?.account ?? "").toUpperCase() + "   " + Agents.ago(root.chat?.used ?? "") }

        Txt {
            width: parent.width
            wrapMode: Text.Wrap
            text: root.chat?.state === "question" ? Redact.mask(root.chat.asks || "It shows a question.") : root.chat?.quiet ? Tasks.silence(root.chat.quiet) + ". " + (root.chat.open ? "Look in its terminal." : "Open it to see.") : root.chat?.state === "interrupted" ? Chats.failure(root.chat) + ". Open it and tell it to go on." : root.chat?.open ? "Go on in its terminal. You can close that: the chat keeps working." + root.can : root.chat?.state === "working" ? "It works in the background. Open it to watch." + root.can : root.chat?.state === "needs permission" ? "It wants to do something and asks you first. Open it to answer." : "It goes on where you left it." + root.can
        }
        Flow {
            width: parent.width
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { visible: !root.chat?.open; text: ["needs permission", "question"].includes(root.chat?.state) ? "ANSWER" : "OPEN CHAT"; primary: root.chat?.needs_you === true; onClicked: Chats.resume(root.chat.id) }
            Button { visible: root.chat?.needs_you === true && !Chats.busy(root.chat); text: "I READ IT"; onClicked: Chats.see(root.chat.id) }
            Button {
                visible: !!root.chat && !root.chat.away && !Chats.busy(root.chat)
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
        visible: !!root.chat?.message && !Chats.busy(root.chat)
        title: "WHAT IT SAID LAST"
        Txt {
            id: message
            property bool all: false
            width: parent.width
            wrapMode: Text.Wrap
            maximumLineCount: all ? 1000 : 12
            text: Redact.mask(Tasks.plain(root.chat?.message ?? ""))
        }
        Button { visible: message.truncated || message.all; text: message.all ? "SHOW LESS" : "SHOW ALL"; onClicked: message.all = !message.all }
    }

    // ---- a chat about a project goes on as work itself
    SettingsSection {
        visible: root.can !== ""
        title: "WANT SOMETHING BUILT?"
        Txt {
            width: parent.width
            wrapMode: Text.Wrap
            text: "Make this chat a piece of work. It goes on with all that was said, and may then change files in " + (root.open.length ? "the folder of its task." : "a copy of the project.") + (root.chat?.edits ? " What it changed in the project's own folder stays there, and does not come along." : "")
        }
        Flow {
            visible: root.open.length > 1
            width: parent.width
            spacing: Tokens.s4
            Repeater {
                model: root.open
                Button {
                    required property var modelData
                    text: Redact.mask(modelData.title.toUpperCase()) + (modelData.pull_request ? "  #" + modelData.pull_request : "")
                    primary: root.taken?.id === modelData.id
                    onClicked: root.picked = modelData.id
                }
            }
        }
        Repeater {
            model: !root.taken ? [] : [
                "Its task comes along: " + Redact.mask(root.taken.title),
                ...(root.taken.pull_request ? ["So does pull request #" + root.taken.pull_request + ". Its agent then hears of new reviews, comments and failed checks. What was written there before your own latest comment counts as answered"] : []),
                "The builder and the reviewer of that task are stopped. The files stay as they are, also what is not committed",
                ...(root.open.length > 1 ? ["The other tasks stay as they are"] : [])
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
        Row {
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { text: "MAKE IT WORK"; primary: true; enabled: root.hold === ""; busy: root.busy !== ""; onClicked: Chats.makeWork(root.chat, "", "", root.taken?.id ?? "") }
            Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.busy ? root.busy.toUpperCase() + "…" : root.hold }
        }
    }

    // ---- one without a project writes down what an agent there gets
    SettingsSection {
        visible: root.can === ""
        title: root.follows ? "WORK STARTED" : "WANT A SEPARATE AGENT FOR IT?"
        Txt { visible: root.task === ""; width: parent.width; wrapMode: Text.Wrap; text: "The chat builds things itself when you ask. To give it to an agent that works on its own, ask in the chat for a handover. It then writes down what you settled, and you start it here in one of your projects." }
        Area {
            id: words
            visible: root.task !== "" && !root.follows
            width: parent.width
            lines: 8
            secret: true
            readonly property string from: root.task
            onFromChanged: text = from
        }
        Txt { visible: root.task !== "" && !root.follows; width: parent.width; wrapMode: Text.Wrap; color: Theme.muted; text: "A new agent gets exactly this text, and has not read the chat. Change what you like." }
        Flow {
            visible: root.task !== "" && !root.follows
            width: parent.width
            spacing: Tokens.s4
            Repeater {
                model: Agents.projects
                Button {
                    required property var modelData
                    text: Redact.mask(modelData.name.toUpperCase())
                    primary: root.target === modelData.path
                    enabled: modelData.account !== ""
                    onClicked: root.picked = modelData.path
                }
            }
        }
        Row {
            visible: root.task !== ""
            topPadding: Tokens.s3
            spacing: Tokens.s4
            Button { visible: root.follows !== null; text: "OPEN IT"; primary: true; onClicked: Agents.page = "chat:" + root.follows.id }
            Button { visible: root.follows === null; text: "MAKE IT WORK"; primary: true; enabled: root.target !== "" && words.text.trim() !== ""; busy: root.busy !== ""; onClicked: Chats.makeWork(root.chat, root.target, words.text.trim()) }
            Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.follows ? Redact.mask(root.follows.title.toUpperCase()) : root.busy ? root.busy.toUpperCase() + "…" : root.target ? "" : "PICK ITS PROJECT" }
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
