// A new task: what to do and in which project, or after which task. One builder starts on it, in a worktree of its own
import QtQuick
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    readonly property var project: Agents.projects.find(p => p.path === Tasks.project) ?? null
    readonly property var earlier: Tasks.after ? Tasks.find(Tasks.after) : null
    readonly property var chat: Tasks.chatId ? Chats.find(Tasks.chatId) : null
    readonly property string busy: Tasks.busy["new"] ?? ""
    readonly property bool ready: Tasks.goal.trim() !== "" && project !== null && project.account !== "" && busy === ""

    loading: busy !== ""
    toast: Tasks.ended["new"]?.text ?? ""
    toastBad: true
    Component.onCompleted: {
        Agents.load();
        if (!project)
            Tasks.project = Agents.projects.length === 1 ? Agents.projects[0].path : "";
    }
    Component.onDestruction: Tasks.set("ended", "new", null)

    SettingsSection {
        visible: Agents.config !== null && Agents.projects.length === 0
        title: "ADD A PROJECT FIRST"
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "A task belongs to a project, which says which account it uses." }
        Button { text: "ADD PROJECT"; primary: true; onClicked: Agents.page = "add" }
    }

    SettingsSection {
        title: root.earlier ? "WHAT SHOULD BE DONE NEXT?" : "WHAT DO YOU WANT DONE?"
        Area {
            id: goal
            width: parent.width
            lines: 5
            secret: true
            hint: "Say it as you would to a colleague. The first line becomes the task's name."
            Component.onCompleted: text = Tasks.goal
            onTextChanged: Tasks.goal = text
            onAccepted: if (root.ready) Tasks.start()
        }
        Row {
            visible: root.chat !== null
            spacing: Tokens.s5
            Txt { anchors.verticalCenter: parent.verticalCenter; text: "From the chat: " + Redact.mask(root.chat?.title ?? "") }
            Button { text: "NOT FROM THAT CHAT"; onClicked: Tasks.chatId = "" }
        }
    }

    SettingsSection {
        visible: root.earlier !== null
        title: "WHAT THE BUILDER KNOWS OF THE EARLIER TASK"
        Txt { width: parent.width; wrapMode: Text.Wrap; font.bold: true; text: "Follows: " + Redact.mask(root.earlier?.title ?? "") }
        Area {
            width: parent.width
            lines: 5
            secret: true
            hint: "Nothing but where its commits are"
            // the page can be here already when another task is followed
            readonly property string from: Tasks.after
            onFromChanged: text = Tasks.told
            onTextChanged: if (Tasks.after) Tasks.told = text
        }
        Txt { width: parent.width; wrapMode: Text.Wrap; text: "Change what you like. It can also look at that task's commits, but not at its chat." }
        Row {
            spacing: Tokens.s4
            Button { text: "BACK TO THAT TASK"; onClicked: Agents.page = "task:" + Tasks.after }
            Button { text: "MAKE IT A SEPARATE TASK"; onClicked: Tasks.after = "" }
        }
    }

    SettingsSection {
        title: "PROJECT"
        visible: Agents.projects.length > 0
        Flow {
            visible: Tasks.worktree === "" && root.earlier === null
            width: parent.width
            spacing: Tokens.s4
            Repeater {
                model: Agents.projects
                Button {
                    required property var modelData
                    text: Redact.mask(modelData.name.toUpperCase())
                    primary: Tasks.project === modelData.path
                    onClicked: Tasks.project = modelData.path
                }
            }
        }
        Row {
            visible: Tasks.worktree !== ""
            spacing: Tokens.s5
            Txt { anchors.verticalCenter: parent.verticalCenter; font.bold: true; text: "Goes on in the worktree " + Redact.mask(Tasks.worktree.split("/").pop()) }
            Button { text: "USE A NEW ONE"; onClicked: Tasks.worktree = "" }
        }
        Txt { visible: root.earlier !== null; font.bold: true; text: Redact.mask(root.project?.name.toUpperCase() ?? "") }
        Txt {
            width: parent.width
            role: "caption"
            color: root.project && root.project.account === "" ? Theme.warn : Theme.muted
            text: !root.project ? "PICK ONE" : root.project.account === "" ? "THIS PROJECT HAS NO ACCOUNT YET. PICK ONE IN ITS SETTINGS"
                : "CLAUDE ACCOUNT: " + root.project.account.toUpperCase() + (Tasks.worktree ? "" : "   ·   NEW WORKTREE AND BRANCH, FROM THE LATEST MAIN")
        }
        Txt {
            readonly property var limits: Agents.limits(root.project?.account ?? "")
            visible: text !== ""
            width: parent.width
            wrapMode: Text.Wrap
            role: "caption"
            color: limits.high ? Theme.warn : Theme.muted
            text: limits.text
        }
    }

    SettingsSection {
        title: "START WITH"
        Row {
            spacing: Tokens.s4
            Button { text: "BUILDER"; primary: !Tasks.planFirst; onClicked: Tasks.planFirst = false }
            Button { text: "PLANNER FIRST"; primary: Tasks.planFirst; onClicked: Tasks.planFirst = true }
        }
        Txt { width: parent.width; wrapMode: Text.Wrap; text: Tasks.planFirst ? "For work that is big or not clear yet. It reads the project, asks you what it needs to know, and writes a plan." : "For work you can say in a few lines." }
    }

    SettingsSection {
        title: "HOW IT WORKS"
        Repeater {
            model: [
                ...(Tasks.planFirst ? ["The planner cannot change files. Nothing is built until you approve its plan"] : []),
                (Tasks.planFirst ? "Then one builder works on it" : "One builder works on it") + ". You can open its chat at any time",
                Tasks.worktree ? "It sees the work that is already there and goes on with it" : "It works in a folder of its own, so your files stay as they are",
                "It commits on its own branch. Pushing and the pull request are yours"
            ]
            Txt { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "·  " + modelData }
        }
    }

    Row {
        x: Tokens.s5
        spacing: Tokens.s4
        Button { text: "START"; primary: true; enabled: root.ready; busy: root.busy !== ""; onClicked: Tasks.start() }
        Txt { anchors.verticalCenter: parent.verticalCenter; role: "caption"; text: root.busy ? root.busy.toUpperCase() + "…" : "[CTRL + ENTER]" }
    }
}
