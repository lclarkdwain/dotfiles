pragma Singleton
// The tasks bots work on (ADR 0026). Reads and writes only through `overdrive agent task`; loaded with the
// shell, as the bar and the notifications say when one needs the user.
import QtQuick
import Quickshell
import Quickshell.Io
import qs.theme

Singleton {
    id: root

    // newest first, finished ones too
    property var list: []
    property bool known: false
    property string error: ""
    readonly property var open: list.filter(t => !t.closed)
    // a work's own tasks are told of by the work
    readonly property var waiting: open.filter(t => t.needs_you && !t.work)
    // no signal tells how these end when a session dies or a question is answered
    readonly property bool moving: open.some(t => ["starting", "working", "in review", "needs permission", "can't tell"].includes(t.state))

    // the NEW TASK form, kept while the window is closed
    property string goal: ""
    property string project: ""
    property string worktree: ""
    // the merged task it follows, and what the builder gets to know of that one
    property string after: ""
    property string told: ""
    property bool planFirst: false
    // the chat that wrote the goal, and what it wrote; the goal may have been changed since
    property string chatId: ""
    property string chatDraft: ""
    property string goalBefore: ""
    // also after a start, which empties the form
    onGoalChanged: {
        if (goal.trim() === "" || replaced(goalBefore, goal))
            chatId = "";
        goalBefore = goal;
    }
    // typing or pasting over all of a text is one change, without an empty text in between. A few letters
    // can be the same at both ends by chance
    function replaced(old: string, now: string): bool {
        const most = Math.min(old.length, now.length);
        let head = 0, tail = 0;
        while (head < most && old[head] === now[head])
            head++;
        while (tail < most - head && old[old.length - 1 - tail] === now[now.length - 1 - tail])
            tail++;
        return head + tail < Math.min(10, old.length / 2);
    }
    // the form is opened from elsewhere, where what is left in it may be about something else
    function leaveChat(): void {
        if (!goal.includes(chatDraft))
            chatId = "";
    }
    function follow(t: var): void {
        if (after !== t.id)
            told = details[t.id].summary;
        after = t.id;
        project = t.project;
        worktree = "";
        leaveChat();
        Agents.page = "new";
    }

    function find(id: string): var {
        return list.find(t => t.id === id) ?? null;
    }
    function say(t: var): string {
        const who = t.work ? "AGENT" : "BUILDER";
        return ({
            "working": t.planning ? "PLANNER WORKING" : who + " WORKING", "starting": "STARTING", "not started": "COULD NOT START", "needs permission": "ASKS PERMISSION", "question": "HAS A QUESTION",
            "done": who + " DONE", "plan ready": "PLAN READY", "wants a reviewer": "WANTS A REVIEWER", "in review": "IN REVIEW", "reviewed": "REVIEW READY", "stopped": "STOPPED, TAKE A LOOK", "interrupted": "CUT OFF, CONTINUE?",
            "chat gone": "ITS CHAT IS GONE", "pull request": "PULL REQUEST #" + t.pull_request, "pull request closed": "PULL REQUEST CLOSED"
        })[t.state] ?? t.state.toUpperCase();
    }
    // a bot's message without its Markdown marks; it is never rendered, as it could load pictures
    function plain(text: string): string {
        let code = false;
        return text.split("\n").map(line => {
            const fence = /^\s*(```|~~~)/.test(line);
            if (fence)
                code = !code;
            if (fence || code)
                return line;
            // a path such as src/**/x/** is not bold
            return line.replace(/^#+ +/, "").replace(/^( *)[-*] +/, "$1·  ")
                .replace(/`([^`]+)`|(^|[\s("'])\*\*(?=[^\s\/])([^*]*[^\s\/*])\*\*(?![\w\/*])/g, (all, span, before, bold) => span ?? before + bold.replace(/`([^`]+)`/g, "$1"));
        }).join("\n");
    }
    function tone(t: var): color {
        return t.needs_you ? Theme.head : ["working", "starting", "in review", "pull request"].includes(t.state) ? Theme.accent : Theme.muted;
    }

    // ---- reading
    property string raw: ""
    property bool again: false
    function load(prs: bool): void {
        if (listP.running) {
            again = true;
            return;
        }
        listP.command = ["overdrive", "--json", "agent", "task", "list", "--all", ...(prs ? ["--pr"] : [])];
        listP.running = true;
    }

    Process {
        id: listP
        stdout: StdioCollector { onStreamFinished: root.took(text) }
        onRunningChanged: if (!running && root.again) {
            root.again = false;
            Qt.callLater(() => root.load(false));
        }
    }

    function took(text: string): void {
        const env = Agents.parse(text);
        if (!env || env.exit !== 0) {
            error = Agents.errorsOf(env);
            return;
        }
        error = Agents.notes(env, "warning").join("\n");
        // the same answer again must not rebuild the lists under the user's hands
        const now = JSON.stringify(env.data);
        if (now === raw && known)
            return;
        const key = t => t.state + t.since, before = {};
        for (const t of list)
            before[t.id] = key(t);
        const news = known ? env.data.filter(t => t.needs_you && !t.work && before[t.id] !== key(t)) : [];
        raw = now;
        list = env.data.sort((a, b) => Date.parse(b.created) - Date.parse(a.created));
        known = true;
        for (const t of news)
            if (!(Agents.open && Agents.showing && Agents.page === "task:" + t.id))
                Quickshell.execDetached(["sh", "-c", '[ "$(notify-send -a overdrive -A open=Open -- "$1" "$2")" = open ] && exec qs -c overdrive ipc call agents show "task:$3"', "sh",
                    t.title, say(t).charAt(0) + say(t).slice(1).toLowerCase(), t.id]);
    }

    // written by every change to a task and by the bots' hooks
    FileView {
        path: (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/overdrive/tasks.changed"
        watchChanges: true
        printErrors: false
        onFileChanged: {
            reload();
            root.load(false);
            settle.restart();
        }
    }
    // a hook runs while its session still counts as busy
    Timer { id: settle; interval: 3000; onTriggered: root.load(false) }
    Timer { interval: Agents.open && Agents.showing ? 10000 : 30000; repeat: true; running: root.moving; onTriggered: root.load(false) }
    Timer { interval: 600000; repeat: true; triggeredOnStart: true; running: root.open.some(t => t.pull_request_state === "open"); onTriggered: root.load(true) }
    Component.onCompleted: load(false)

    // ---- one task's changes, by id
    property var details: ({})
    readonly property bool looking: showP.running && showP.fresh
    // fresh: also asks GitHub when that was just done
    function inspect(id: string, fresh = false): void {
        if (showP.running) {
            showP.next = id;
            showP.nextFresh = fresh;
            return;
        }
        showP.ident = id;
        showP.fresh = fresh;
        showP.page = Agents.page;
        showP.command = ["overdrive", "--json", "agent", "task", "show", ...(fresh ? ["--fresh"] : []), id];
        showP.running = true;
    }
    Process {
        id: showP
        property string ident: ""
        property string next: ""
        property bool fresh: false
        property bool nextFresh: false
        property string page: ""
        stdout: StdioCollector {
            onStreamFinished: {
                const env = Agents.parse(text);
                const wrong = env ? Agents.notes(env, "warning").join("\n") : "";
                if (showP.fresh && (wrong || env?.exit !== 0))
                    root.set("ended", showP.page, { text: wrong || Agents.errorsOf(env), bad: true });
                if (env && env.exit === 0 && JSON.stringify(env.data) !== JSON.stringify(root.details[showP.ident]))
                    root.details = Object.assign({}, root.details, { [showP.ident]: env.data });
            }
        }
        onRunningChanged: if (!running && next !== "") {
            const id = next, look = nextFresh;
            next = "";
            Qt.callLater(() => root.inspect(id, look));
        }
    }

    // ---- changes. What runs per task, "new" for one that has no name yet
    property var busy: ({})
    // how the last one ended: { text, bad }
    property var ended: ({})
    // what is typed for a task's bot, by id (and ":change" for a change of its plan), until it was sent
    property var drafts: ({})

    function set(map: string, key: string, value: var): void {
        const m = Object.assign({}, root[map]);
        if (value === null)
            delete m[key];
        else
            m[key] = value;
        root[map] = m;
    }
    // in a scope of its own: Claude Code's background service may start here, and has to outlive the shell.
    // Without OOMPolicy, one process that runs out of memory ends all of its sessions
    function run(key: string, what: string, args: var, group = "task"): void {
        if (busy[key])
            return;
        set("ended", key, null);
        set("busy", key, what);
        action.createObject(root, { key: key, sends: ["send", "approve", "change"].includes(args[0]), command: ["systemd-run", "--user", "--scope", "--quiet", "--collect", "--property=OOMPolicy=continue", "overdrive", "--json", "--yes", "agent", group, ...args] }).running = true;
    }
    function start(): void {
        run("new", "Starting", ["new", ...(after ? ["--after", after, "--told=" + told] : worktree ? ["--worktree", worktree] : ["--project", project]), ...(planFirst ? ["--plan"] : []), ...(chatId ? ["--chat", chatId, "--draft=" + chatDraft] : []), "--", goal]);
    }
    function chat(id: string, reviewer = false): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "task", "chat", "--mark", ...(reviewer ? ["--reviewer"] : []), id]);
    }

    // a chat about the task that changes nothing
    function ask(id: string): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "task", "ask", "--mark", id]);
    }

    Component {
        id: action
        Process {
            id: proc
            property string key: ""
            property string text: ""
            property bool sends: false
            stdout: SplitParser {
                onRead: line => {
                    proc.text += line + "\n";
                    const l = Agents.parse(line);
                    if (l?.event === "created") {
                        // it has a page of its own now, and the form is free for the next
                        root.set("busy", proc.key, null);
                        root.set("busy", l.message, "Starting");
                        proc.key = l.message;
                        root.goal = "";
                        root.worktree = "";
                        root.after = "";
                        root.told = "";
                        root.planFirst = false;
                        if (Agents.page === "new" && root.find(l.message))
                            Agents.page = "task:" + l.message;
                        else if (Agents.page === "new")
                            Agents.next = "task:" + l.message;
                        root.load(false);
                    } else if (l?.event) {
                        root.set("busy", proc.key, l.message);
                    }
                }
            }
            onRunningChanged: {
                if (running)
                    return;
                // over several lines, unless it told its progress
                const result = Agents.parse(text), bad = result?.exit !== 0;
                root.set("busy", key, null);
                if (sends && !bad) {
                    root.set("drafts", key, null);
                    root.set("drafts", key + ":change", null);
                }
                // a step that failed is told by the task itself
                if (bad ? !(result?.data?.problem) : true)
                    root.set("ended", key, { text: bad ? Agents.errorsOf(result) : [result.data?.said ?? "Done", ...Agents.notes(result, "warning")].join("\n"), bad: bad });
                root.load(false);
                if (!key.startsWith("chat:"))
                    root.inspect(key);
                destroy();
            }
        }
    }
}
