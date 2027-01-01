pragma Singleton
// The tasks of works (ADR 0027), and old ones from before. Reads and writes only through `overdrive agent task`;
// the work says when one needs the user.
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
    // no signal tells how these end when a session dies or a question is answered
    readonly property bool moving: open.some(t => ["starting", "working", "in review", "needs permission", "can't tell"].includes(t.state) || t.doing)

    function find(id: string): var {
        return list.find(t => t.id === id) ?? null;
    }
    function files(all: var): string {
        return all.slice(0, 5).join(", ") + (all.length > 5 ? " and " + (all.length - 5) + " more" : "");
    }
    // the same files that another task of the work changes, a sentence for each
    function shared(detail: var): var {
        return (detail?.shared ?? []).map(s => Redact.mask(s.title + " changes the same " + (s.files.length === 1 ? "file" : "files") + ": " + files(s.files)));
    }
    // the same of two other tasks, as the agent that holds the plan was told. own is its own task, which shared has
    function sharedBetween(all: var, own: string): var {
        const open = t => t && !t.closed && !merged(t);
        return (all ?? []).filter(s => s.files?.length && !s.tasks.includes(own)).map(s => ({ files: s.files, tasks: s.tasks.map(id => find(id)) })).filter(s => s.tasks.every(open)).map(s => Redact.mask(s.tasks.map(t => t.title).join(" and ") + " change the same " + (s.files.length === 1 ? "file" : "files") + ": " + files(s.files)));
    }
    // what an agent wrote of the time after merging says that nothing is left, as cmd_agent_chat.go reads it
    function nothing(text: string): bool {
        return /^\s*($|nothing\s*([.!]|$))/i.test(text);
    }
    // why the steps for after merging may be wrong by now; "" when the agent stands for them
    function doubt(t: var): string {
        return ({ "builder": "Written before this became work", "edited": "Written before the description on GitHub was changed" })[t?.after_merging_doubt] ?? "";
    }
    function merged(t: var): bool {
        return !!t.merge_commit && !t.undo_commit || t.pull_request_state === "merged";
    }
    function say(t: var): string {
        // a work's: it is done with, and only its folder and branch may be left
        if (t.work && merged(t) && ["merged", "finished"].includes(t.state))
            return t.closed ? "MERGED" : t.adopted ? "MERGED, STILL OPEN" : "MERGED, NOT CLEANED UP";
        if (t.quiet)
            return (t.state === "in review" ? "REVIEWER" : "AGENT") + " IS QUIET";
        return ({
            "working": "AGENT WORKING", "starting": "STARTING", "not started": "COULD NOT START", "needs permission": "ASKS PERMISSION", "question": "HAS A QUESTION",
            "done": "AGENT DONE", "in review": "IN REVIEW", "reviewed": "REVIEW READY", "stopped": "STOPPED, TAKE A LOOK", "interrupted": "CUT OFF, CONTINUE?",
            "pull request": "PULL REQUEST #" + t.pull_request, "pull request closed": "PULL REQUEST CLOSED", "unchanged": "NOTHING TO CHANGE"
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
    // of an agent at work, or a reviewer, from which nothing came for long
    // what runs for it that this shell did not start, or does not know of any more
    function doing(t: var): string {
        return t?.doing ? t.doing.what + ", since " + Qt.formatTime(new Date(t.doing.since), "HH:mm") : "";
    }
    function silence(quiet: string): string {
        return "Nothing came from it for " + Agents.ago(quiet).toLowerCase() + ". It may be stuck, or wait for something slow";
    }
    function tone(t: var): color {
        return t.work && merged(t) ? Theme.muted : t.needs_you ? Theme.head : ["working", "starting", "in review", "pull request"].includes(t.state) ? Theme.accent : Theme.muted;
    }

    // ---- reading
    property string raw: ""
    property bool again: false
    // the page that is shown gets its tasks whole; the others only what a list shows, which is a third of it
    readonly property string shown: Agents.open && /^(task|chat):/.test(Agents.page) ? Agents.page.slice(5) : ""
    onShownChanged: load(false)
    // a program from before the merge does not know how to leave something out
    property bool whole: false
    function load(prs: bool): void {
        if (listP.running) {
            again = true;
            return;
        }
        listP.command = ["overdrive", "--json", "agent", "task", "list", "--all", ...(prs ? ["--pr"] : []), ...(whole ? [] : shown ? ["--full", shown] : ["--slim"])];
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
        // 2 is how it refuses a flag
        if (env?.exit === 2 && !whole) {
            whole = true;
            Qt.callLater(() => root.load(false));
            return;
        }
        if (!env || env.exit !== 0) {
            error = Agents.errorsOf(env);
            return;
        }
        error = Agents.notes(env, "warning").join("\n");
        // the same answer again must not rebuild the lists under the user's hands
        const now = JSON.stringify(env.data);
        if (now === raw && known)
            return;
        raw = now;
        list = env.data.sort((a, b) => Date.parse(b.created) - Date.parse(a.created));
        known = true;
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
    Component.onCompleted: load(false)

    // ---- one task's changes, by id
    property var details: ({})
    // details has the answer, and no newer one is asked for
    signal inspected(id: string)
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
                if (env?.exit === 0 && showP.next === "")
                    root.inspected(showP.ident);
            }
        }
        onRunningChanged: if (!running && next !== "") {
            const id = next, look = nextFresh;
            next = "";
            Qt.callLater(() => root.inspect(id, look));
        }
    }

    // ---- how much tasks changed, by id: { files, added, removed }
    property var sizes: ({})
    function measure(ids: var): void {
        if (sizeP.running) {
            sizeP.next = ids;
            return;
        }
        if (ids.length === 0)
            return;
        sizeP.command = ["overdrive", "--json", "agent", "task", "sizes", ...ids];
        sizeP.running = true;
    }
    Process {
        id: sizeP
        property var next: []
        stdout: StdioCollector {
            onStreamFinished: {
                const env = Agents.parse(text);
                if (env?.exit === 0)
                    root.sizes = Object.assign({}, root.sizes, env.data);
            }
        }
        onRunningChanged: if (!running && next.length) {
            const ids = next;
            next = [];
            Qt.callLater(() => root.measure(ids));
        }
    }

    // ---- changes. What runs per task
    property var busy: ({})
    // how the last one ended: { text, bad }
    property var ended: ({})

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
        action.createObject(root, { key: key, command: ["systemd-run", "--user", "--scope", "--quiet", "--collect", "--property=OOMPolicy=continue", "overdrive", "--json", "--yes", "agent", group, ...args] }).running = true;
    }
    function reviewer(id: string): void {
        Jobs.openApart("the chat", [...Config.agentTerminal, "overdrive", "agent", "task", "chat", "--mark", "--reviewer", id]);
    }

    Component {
        id: action
        Process {
            id: proc
            property string key: ""
            property string text: ""
            stdout: SplitParser {
                onRead: line => {
                    proc.text += line + "\n";
                    const l = Agents.parse(line);
                    if (l?.event)
                        root.set("busy", proc.key, l.message);
                }
            }
            onRunningChanged: {
                if (running)
                    return;
                // over several lines, unless it told its progress
                const result = Agents.parse(text), bad = result?.exit !== 0;
                root.set("busy", key, null);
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
