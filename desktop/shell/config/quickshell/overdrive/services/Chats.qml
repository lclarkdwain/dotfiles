pragma Singleton
// Chats about a project in which nothing is built, and those without one (ADR 0026). Reads and writes only through `overdrive agent chat`
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    // last used first, put away ones too
    property var list: []
    property bool known: false
    property string error: ""
    readonly property var here: list.filter(c => !c.away)

    function find(id: string): var {
        return list.find(c => c.id === id) ?? null;
    }

    // the task started from what it wrote; null when it wrote another since, or that task is gone or discarded
    function started(c: var): var {
        const t = c?.started ? Tasks.find(c.started) : null;
        return t && t.closed !== "discarded" ? t : null;
    }
    function doing(c: var): string {
        return c?.state === "working" ? "WORKING" : c?.state ? "ASKS PERMISSION" : "";
    }
    function wrote(c: var): string {
        return !c.task ? "" : started(c) ? "TASK STARTED" : "WROTE A TASK";
    }

    property string raw: ""
    property bool again: false
    function load(): void {
        if (listP.running)
            again = true;
        else
            listP.running = true;
    }
    Process {
        id: listP
        command: ["overdrive", "--json", "agent", "chat", "list", "--all"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = Agents.parse(text), ok = env?.exit === 0;
                root.error = ok ? Agents.notes(env, "warning").join("\n") : Agents.errorsOf(env);
                // the same answer again must not rebuild the lists under the user's hands
                const now = ok ? JSON.stringify(env.data) : root.raw;
                if (now !== root.raw) {
                    root.tell(root.known && ok ? env.data : []);
                    root.raw = now;
                    root.list = env.data;
                }
                root.known = true;
            }
        }
        onRunningChanged: if (!running && root.again) {
            root.again = false;
            Qt.callLater(root.load);
        }
    }
    // a chat goes on without its terminal, so it has to say when it is done or asks something
    function tell(now: var): void {
        for (const c of now) {
            const before = find(c.id);
            if (before?.state && before.state !== c.state && c.state !== "working" && !c.open && !c.away)
                Quickshell.execDetached(["sh", "-c", '[ "$(notify-send -a overdrive -A open=Open -- "$1" "$2")" = open ] && exec qs -c overdrive ipc call agents show "chat:$3"', "sh",
                    c.title, c.state ? "Asks permission" : "Your turn", c.id]);
        }
    }
    FileView {
        path: (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/overdrive/chats.changed"
        watchChanges: true
        printErrors: false
        onFileChanged: {
            reload();
            root.load();
            settle.restart();
        }
    }
    // a hook runs while its session still counts as busy
    Timer { id: settle; interval: 3000; onTriggered: root.load() }
    // nothing tells when its terminal is closed, or when a session dies
    Timer { interval: 5000; repeat: true; running: Agents.open && Agents.showing && root.here.some(c => c.open || c.state); onTriggered: root.load() }
    Timer { interval: 30000; repeat: true; running: root.here.some(c => c.state); onTriggered: root.load() }
    Component.onCompleted: load()

    // edits: Claude as usual, which may change the project's files
    function start(project: string, edits: bool): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "chat", "new", "--mark", ...(edits ? ["--edits"] : []), "--project", Agents.project(project).path]);
    }
    function startOn(account: string): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "chat", "new", "--mark", "--account", account]);
    }
    function resume(id: string): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "chat", "open", "--mark", id]);
    }
    function putAway(id: string): void {
        Jobs.act("Putting the chat away", ["overdrive", "agent", "chat", "away", id]);
    }
    // fills in the NEW TASK form; what was typed there stays, below it
    function makeTask(c: var): void {
        if (!Tasks.goal.includes(c.task))
            Tasks.goal = c.task + (Tasks.goal.trim() ? "\n\n" + Tasks.goal : "");
        Tasks.chatId = c.id;
        Tasks.chatDraft = c.task;
        // without one, the form asks
        Tasks.project = c.project || c.for || "";
        Tasks.worktree = "";
        Tasks.after = "";
        Agents.page = "new";
    }
}
