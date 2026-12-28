pragma Singleton
// Chats about a project in which nothing is built, those without one (ADR 0026), and pieces of work, which have a
// report (ADR 0027). Reads and writes only through `overdrive agent chat`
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
    readonly property var works: here.filter(c => c.report)
    readonly property var needing: works.filter(c => c.needs_you)

    function find(id: string): var {
        return list.find(c => c.id === id) ?? null;
    }

    // the task started from what it wrote; null when it wrote another since, or that task is gone or discarded
    function started(c: var): var {
        const t = c?.started ? Tasks.find(c.started) : null;
        return t && t.closed !== "discarded" ? t : null;
    }
    // something goes on in it, so its state will change
    function moves(c: var): bool {
        return c.report ? ["working", "needs permission", "in review", "starting", "can't tell", "news from github"].includes(c.state) : !!c.state;
    }
    function say(c: var): string {
        return ({
            "working": "WORKING", "needs permission": "ASKS PERMISSION", "goal suggested": "SUGGESTS A GOAL", "question": "HAS A QUESTION", "done": "DONE, TAKE A LOOK", "stopped": "STOPPED, TAKE A LOOK",
            "interrupted": "CUT OFF, CONTINUE?", "your turn": "YOUR TURN", "in review": "IN REVIEW", "reviewed": "REVIEW READY", "merged": "MERGED", "pull request": "PULL REQUEST", "pull request closed": "PULL REQUEST CLOSED", "not started": "COULD NOT START",
            "feedback": "NEW FEEDBACK", "news from github": "READS FEEDBACK", "ready to send": "READY TO SEND", "approved": "APPROVED, MERGE IT"
        })[c.state] ?? (c.state ?? "").toUpperCase();
    }
    function doing(c: var): string {
        return c?.report ? say(c) : c?.state === "working" ? "WORKING" : c?.state ? "ASKS PERMISSION" : "";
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
            if (c.report) {
                if (before && before.state !== c.state && (c.needs_you || c.state === "your turn") && !c.open && !c.away)
                    show(c, say(c).charAt(0) + say(c).slice(1).toLowerCase());
                continue;
            }
            if (before?.state && before.state !== c.state && c.state !== "working" && !c.open && !c.away)
                show(c, c.state ? "Asks permission" : "Your turn");
        }
    }
    function show(c: var, what: string): void {
        if (Agents.open && Agents.showing && Agents.page === "chat:" + c.id)
            return;
        Quickshell.execDetached(["sh", "-c", '[ "$(notify-send -a overdrive -A open=Open -- "$1" "$2")" = open ] && exec qs -c overdrive ipc call agents show "chat:$3"', "sh", c.title, what, c.id]);
    }
    // a work stands where its task stands
    Connections {
        target: Tasks
        function onListChanged() { if (root.works.length) settle.restart(); }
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
    Timer { interval: 5000; repeat: true; running: Agents.open && Agents.showing && root.here.some(c => c.open || root.moves(c)); onTriggered: root.load() }
    Timer { interval: 30000; repeat: true; running: root.here.some(c => root.moves(c)); onTriggered: root.load() }
    Component.onCompleted: load()

    // edits: Claude as usual, which may change the project's files
    function start(project: string, edits: bool): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "chat", "new", "--mark", ...(edits ? ["--edits"] : []), "--project", Agents.project(project).path]);
    }
    function work(project: string): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "chat", "new", "--mark", "--work", "--project", Agents.project(project).path]);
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
