pragma Singleton
// The AGENTS window's state: accounts, projects and their worktrees. Reads and writes only through
// `overdrive agent`; here and not in the pages, so a removal goes on while the window is closed.
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import qs.theme

Singleton {
    id: root

    property bool open: false
    // "overview", "accounts", "add", "newwork", "newchat", "project:" and its path, "task:" and its id, or "chat:" and its id
    property string page: "overview"
    // what a task's page asks as it opens
    property string form: ""

    // what `agent list` says: { accounts, folders, projects, uses }
    property var config: null
    property string error: ""
    readonly property alias loading: listP.running
    readonly property var accounts: config ? Object.keys(config.accounts || {}).sort() : []
    readonly property var folders: config?.folders ?? []
    // [{ path, name, account, disposable, merge, mergeAs, quiet }]
    readonly property var projects: (config?.projects ?? []).map(p => ({
        path: p.path, name: p.path.split("/").pop(), account: (config.uses || {})[p.path] || p.account || "", disposable: p.disposable || [], merge: p.merge === true, mergeAs: p.merge_as === undefined ? "" : p.merge_as || "commits", quiet: p.quiet === true
    }))

    // the work that is open here, or whose task is
    readonly property string within: page.startsWith("chat:") ? page.slice(5) : page.startsWith("task:") ? (Tasks.find(page.slice(5))?.chat ?? "") : ""
    readonly property var quiet: Chats.list.filter(c => c.report && (!c.away || c.id === within))

    function taskPage(t: var): var {
        return { id: "task:" + t.id, file: "AgentTaskPage", name: Redact.mask(t.title.toUpperCase()), label: Redact.mask(t.title), status: Tasks.say(t), tone: Tasks.tone(t),
            sub: Redact.mask(t.repo.split("/").pop() + " / " + t.id), words: Redact.active ? "" : t.goal };
    }
    // a task that is under no work in the list, only while it is open here: an old one, or one whose work is gone
    readonly property var calm: Tasks.list.filter(t => "task:" + t.id === page && !(t.work && quiet.some(c => c.id === t.chat)))

    // pages of what needs the user
    readonly property var needing: Chats.needing.map(c => "chat:" + c.id)

    function workPage(c: var): var {
        return { id: "chat:" + c.id, file: "AgentWorkPage", name: Redact.mask(c.title.toUpperCase()), label: Redact.mask(c.title), status: c.away ? "PUT AWAY" : Chats.say(c), tone: c.needs_you ? Theme.head : Chats.moves(c) ? Theme.accent : Theme.muted,
            sub: Redact.mask([c.repo.split("/").pop(), Chats.at(c)].filter(s => s).join(" / ")), words: Redact.active ? "" : c.asked ?? "" };
    }
    // a work, and under it the task that is open here, and those that are not finished when there are several: one alone says
    // the same as its work. Then the works of its separate agents, whose own tasks do too
    function workPages(all: var, row: var): var {
        const c = row.chat, tasks = (c.tasks ?? []).map(id => Tasks.find(id)).filter(t => t?.work), open = tasks.filter(t => !t.closed && !Tasks.merged(t));
        // the list at the side is for works: a task is a page of its work, and is in the list unseen while it is open
        const own = tasks.filter(t => "task:" + t.id === page);
        const self = Object.assign(workPage(c), { holds: own.map(t => "task:" + t.id) }), pr = open.length === 1 && open[0].pull_request ? "#" + open[0].pull_request : "";
        if (pr && !c.away)
            self.status += (c.state === "pull request" ? " " : " · ") + pr;
        return [...all, row.depth === 0 ? Object.assign(self, { mark: c.report?.lead ? "lead" : "work", status: (c.report?.lead ? "LEAD · " : "") + self.status }) : Object.assign(self, { under: true, label: [c.line, self.label].filter(s => s).join("  "), status: (c.name ? "BUILDER · " : "AGENT · ") + self.status }), ...own.map(t => Object.assign(taskPage(t), { hidden: true }))];
    }
    function chatPage(c: var): var {
        if (c.report)
            return workPage(c);
        return { id: "chat:" + c.id, file: "AgentChatPage", name: Redact.mask(c.title.toUpperCase()), label: Redact.mask(c.title), status: Chats.doing(c) || Chats.wrote(c) || (c.repo ? Redact.mask(c.repo.split("/").pop().toUpperCase()) + (c.edits ? "  ·  CAN EDIT" : "") : c.account.toUpperCase()), tone: c.needs_you ? Theme.head : c.open || Chats.busy(c) ? Theme.accent : Theme.muted,
            sub: Redact.mask((c.repo.split("/").pop() || c.account + " account") + " / chat"), words: "" };
    }

    // ---- what the list at the side folds away, so that it does not grow with every work and chat
    // what the user shut or opened, by the key of the group: kept in a file, so that it is so after a restart too
    readonly property var folds: kept.folds ?? ({})
    function setFold(key: string, shut: bool): void {
        kept.folds = Object.assign({}, kept.folds ?? {}, { [key]: shut });
    }
    FileView {
        path: (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/overdrive/agents-window.json"
        atomicWrites: true
        printErrors: false
        onAdapterUpdated: writeAdapter()
        onLoadFailed: err => {
            if (err === FileViewError.FileNotFound)
                writeAdapter();
        }
        JsonAdapter {
            id: kept
            property var folds: ({})
        }
    }
    readonly property var elsewhere: quiet.filter(c => !projects.some(p => p.path === c.project))
    readonly property var chats: Chats.list.filter(c => !c.report && (!c.away || "chat:" + c.id === page))
    // merged with nothing left to do, and part of nothing that still goes on
    function finished(c: var): bool {
        return c.state === "merged" && !c.needs_you && !c.away && !Chats.restParked(c) && !Chats.parentOf(c) && !quiet.some(o => Chats.parentOf(o)?.id === c.id);
    }
    // the pages of works and of their separate agents. Those of a lead's agents that are merged with nothing left go
    // last, behind a line that says how many they are
    function family(rows: var): var {
        const over = r => r.depth > 0 && r.chat.state === "merged" && !r.chat.needs_you && !Chats.due(r.chat).length && "chat:" + r.chat.id !== page, out = [];
        for (let i = 0; i < rows.length;) {
            let end = i + 1;
            while (end < rows.length && rows[end].depth > 0)
                end++;
            const own = rows.slice(i, end), flat = own.every(r => r.depth <= 1), done = flat ? own.filter(over) : [];
            const first = (flat ? own.filter(r => !over(r)) : own).reduce(workPages, []);
            if (done.length > 1) {
                const key = "family:" + rows[i].chat.id;
                first[first.length - 1] = Object.assign({}, first[first.length - 1], { foldAfter: { key: key, summary: done.length + " DONE" } });
                out.push(...first, ...done.reduce(workPages, []).map(p => Object.assign({}, p, { inFold: key })));
            } else {
                out.push(...own.reduce(workPages, []));
            }
            i = end;
        }
        return out;
    }
    function sum(works: var): string {
        const n = works.length, you = works.filter(c => c.needs_you).length, busy = works.filter(c => !c.needs_you && Chats.moves(c)).length;
        return [n + (n === 1 ? " WORK" : " WORKS"), you ? you + (you === 1 ? " NEEDS YOU" : " NEED YOU") : "", busy ? busy + " AT WORK" : ""].filter(t => t).join("  ·  ");
    }
    readonly property var groups: [
        { name: "", pages: [
            ...(projects.length ? [{ id: "overview", file: "AgentOverviewPage", name: "OVERVIEW", code: "=", note: needing.length ? needing.length + " !" : "", sub: needing.length ? needing.length + (needing.length === 1 ? " needs you" : " need you") : "nothing needs you", words: "all work agents limit" }] : []),
            ...(projects.length ? [{ id: "newwork", file: "AgentNewWorkPage", name: "NEW WORK", code: "+", sub: "", words: "start agent claude chat" }] : []),
            ...(accounts.length ? [{ id: "newchat", file: "AgentNewChatPage", name: "NEW CHAT", code: "+", sub: "", words: "ask question claude" }] : [])
        ] },
        // a project and its works fold to the project and a line that says what is in it; its finished works apart
        ...projects.reduce((all, p, i) => {
            const own = quiet.filter(c => c.project === p.path), over = own.filter(finished), rest = own.filter(c => !over.includes(c));
            return all.concat([{ name: i === 0 ? "PROJECTS" : "", fold: "project:" + p.path, keep: 1, shut: rest.length > 6 && !rest.some(c => c.needs_you), summary: sum(rest), pages: [{
                id: "project:" + p.path, file: "AgentProjectPage", name: Redact.mask(p.name.toUpperCase()), code: String(i + 1).padStart(2, "0"),
                note: p.account.toUpperCase() || "NO ACCOUNT", sub: "project / " + (p.account || "no") + " account"
            }, ...family(Chats.tree(rest)), ...calm.filter(t => t.project === p.path).map(taskPage)] },
            { name: "", fold: "done:" + p.path, keep: 0, shut: true, summary: over.length + " DONE", pages: Chats.tree(over).reduce(workPages, []) }]);
        }, []),
        { name: "OTHER WORK", fold: "other", keep: 0, shut: elsewhere.length > 6 && !elsewhere.some(c => c.needs_you), summary: sum(elsewhere), pages: family(Chats.tree(elsewhere)) },
        { name: "OTHER TASKS", pages: calm.filter(t => !projects.some(p => p.path === t.project)).map(taskPage) },
        { name: "CHATS", fold: "chats", keep: 5, shut: true, summary: (chats.length - 5) + " MORE", pages: chats.map(chatPage) },
        { name: "SETUP", pages: [
            { id: "accounts", file: "AgentAccountsPage", name: "AGENT ACCOUNTS", sub: "", words: "claude login folder work personal" },
            { id: "add", file: "AgentAddPage", name: "ADD PROJECT", sub: "", words: "new repository folder" }
        ] }
    ].filter(g => g.pages.length > 0)
    readonly property var pages: groups.reduce((all, g) => all.concat(g.pages), [])
    readonly property int index: pages.findIndex(p => p.id === page)

    function show(id: string): void {
        if (id || !open)
            page = id || "overview";
        load();
        Tasks.load(true);
        Chats.load();
        Panels.open = "";
        // it opens in its special workspace, which shows; already open, it may be hidden there or moved out
        const w = open ? Hyprland.toplevels.values.find(t => t.title === "Overdrive Agents") : null;
        if (w?.wayland)
            Hypr.focusWindow(w.wayland);
        open = true;
    }
    // the special workspace the window and the chats open in (hypr/rules/windows.lua)
    readonly property bool showing: Hypr.special[Hyprland.focusedMonitor?.name ?? ""] === "agents"
    // hides the window and the chats, and keeps them
    function toggle(): void {
        if (open && showing)
            Hypr.toggleSpecial("agents");
        else
            show("");
    }
    // for the user's own work: a window opened now would land in the special workspace
    function outside(run: var): void {
        if (showing)
            Hypr.toggleSpecial("agents");
        run();
    }

    // the last line of output is the result; the ones before it are progress and questions
    function parse(text: string): var {
        for (const s of [text, text.trim().split("\n").pop()]) {
            try {
                return JSON.parse(s);
            } catch (e) {}
        }
        return null;
    }
    function notes(env: var, level: string): var {
        return ((env && env.messages) || []).filter(m => m.level === level).map(m => m.text);
    }
    function errorsOf(env: var): string {
        return notes(env, "error").join("\n") || (env ? "it stopped with exit code " + env.exit : "overdrive gave no answer");
    }

    function load(): void {
        listP.running = true;
    }

    // the page to show once the change that made it has been read back
    property string next: ""
    Process {
        id: listP
        command: ["overdrive", "--json", "agent", "list"]
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.parse(text);
                if (env && env.exit === 0) {
                    root.config = env.data;
                    root.error = "";
                } else {
                    root.error = root.errorsOf(env);
                }
                if (root.next !== "" && !root.next.startsWith("task:")) {
                    root.page = root.next;
                    root.next = "";
                }
                root.settle();
            }
        }
    }
    // a page that is gone
    function settle(): void {
        if (config && Tasks.known && Chats.known && next === "" && index < 0)
            page = projects.length ? "overview" : "accounts";
    }
    Connections {
        target: Tasks
        function onListChanged() {
            if (root.next.startsWith("task:") && Tasks.find(root.next.slice(5))) {
                root.page = root.next;
                root.next = "";
            }
            Qt.callLater(root.settle);
        }
    }

    Connections {
        target: Chats
        function onKnownChanged() { Qt.callLater(root.settle); }
        function onListChanged() { Qt.callLater(root.settle); }
    }

    // ---- changes to the accounts file, one at a time
    readonly property alias changing: changeP.running
    property string said: ""
    property bool saidBad: false
    // a change that needs a yes first: { why: [lines], prompt, args, then }
    property var asked: null

    function change(args: var, then: string, yes: bool): void {
        if (changeP.running)
            return;
        said = "";
        asked = null;
        changeP.args = args;
        changeP.then = then;
        // an empty stdin: a question then ends the command and is asked here, else it would wait for an answer
        changeP.command = ["sh", "-c", 'exec "$@" </dev/null', "sh", "overdrive", "--json", ...(yes ? ["--yes"] : []), "agent", ...args];
        changeP.running = true;
    }
    function answer(yes: bool): void {
        const a = asked;
        asked = null;
        if (yes && a)
            change(a.args, a.then, true);
    }

    Process {
        id: changeP
        property var args: []
        property string then: ""
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.parse(text);
                if (env && env.exit === 0) {
                    root.saidBad = false;
                    root.said = ["Saved", ...root.notes(env, "warning")].join("\n");
                    root.next = changeP.then;
                    root.load();
                    Tasks.load(false); // a task's page has its project's settings
                    return;
                }
                for (const l of text.split("\n")) {
                    try {
                        const q = JSON.parse(l);
                        if (q.ask) {
                            root.asked = { why: root.notes(env, "warning"), prompt: q.prompt, args: changeP.args, then: changeP.then };
                            return;
                        }
                    } catch (e) {}
                }
                root.saidBad = true;
                root.said = root.errorsOf(env);
            }
        }
    }

    // ---- worktrees
    // project path to { report, error }
    property var reports: ({})
    property string wanted: ""
    readonly property string scanning: scanP.running ? scanP.path : ""

    // in a scope of its own: git reads every file, and that cache would fill the shell's memory limit
    readonly property var apart: ["systemd-run", "--user", "--scope", "--quiet", "--collect", "--property=MemoryHigh=1G", "nice", "-n", "10"]

    function scan(path: string): void {
        wanted = path;
        if (!scanP.running)
            startScan();
    }
    function startScan(): void {
        scanP.path = wanted;
        wanted = "";
        scanP.command = [...apart, "overdrive", "--json", "agent", "worktree", "list", scanP.path];
        scanP.running = true;
    }

    Process {
        id: scanP
        property string path: ""
        stdout: StdioCollector {
            onStreamFinished: {
                const env = root.parse(text), ok = env && env.exit === 0;
                root.reports = Object.assign({}, root.reports, { [scanP.path]: { report: ok ? env.data : null, error: ok ? "" : root.errorsOf(env) } });
            }
        }
        onRunningChanged: if (!running && root.wanted !== "")
            Qt.callLater(root.startScan)
    }

    // the removal running or last ended: { path, total, done, removed, kept, error }
    property var removal: null
    readonly property alias removing: removeP.running

    function remove(path: string, trees: var): void {
        if (removeP.running || trees.length === 0)
            return;
        removal = { path: path, total: trees.length, done: 0, removed: [], kept: ({}), error: "" };
        removeP.result = null;
        // --yes: the page showed the list and asked; each one is still checked again
        removeP.command = [...apart, "overdrive", "--json", "--yes", "agent", "worktree", "remove", ...trees];
        removeP.running = true;
    }
    // ends after the one being removed
    function stopRemoving(): void {
        removeP.signal(2);
    }

    Process {
        id: removeP
        property var result: null
        stdout: SplitParser {
            onRead: line => {
                let l = null;
                try {
                    l = JSON.parse(line);
                } catch (e) {
                    return;
                }
                if (l.event === "removed")
                    root.removal = Object.assign({}, root.removal, { done: root.removal.done + 1 });
                else if (l.exit !== undefined)
                    removeP.result = l;
            }
        }
        onRunningChanged: {
            if (running)
                return;
            const env = result, r = root.removal, kept = env?.data?.kept ?? {};
            const bad = !env || !env.data;
            root.removal = Object.assign({}, r, { removed: env?.data?.removed ?? [], kept: kept, error: bad ? root.errorsOf(env) : "" });
            root.scan(r.path);
            if (!root.open)
                Quickshell.execDetached(["notify-send", "-a", "overdrive", "--", "Worktrees", bad ? "Removing them stopped" : r.done + " removed" + (Object.keys(kept).length ? ", " + Object.keys(kept).length + " kept" : "")]);
        }
    }

    // a page of an account's GitHub, in the browser that is signed in there
    function web(account: string, url: string): void {
        if (config?.browsers && account)
            Jobs.openApart("the page", ["overdrive", "agent", "open", "--account", account, url]);
        else // the program is older than this file
            Qt.openUrlExternally(url);
    }

    // ---- terminals
    function claude(account: string, folder: string): void {
        Jobs.openApart("Claude", [...Config.agentTerminal, "env", "-C", folder || Quickshell.env("HOME"), "overdrive", "agent", "run", "--mark", "--account", account, "claude"]);
    }
    // what the ages on the pages count from
    SystemClock { id: clock; enabled: root.open; precision: SystemClock.Minutes }
    function ago(iso: string): string {
        clock.date;
        const h = (Date.now() - Date.parse(iso)) / 3600000;
        if (!(h < 24 * 365 * 20))
            return "";
        const [n, unit] = h < 1 ? [h * 60, "MIN"] : h < 24 ? [h, "HOUR"] : h < 24 * 14 ? [h / 24, "DAY"] : [h / 24 / 7, "WEEK"];
        return n < 1 ? "JUST NOW" : Math.floor(n) + " " + unit + (unit === "MIN" || Math.floor(n) === 1 ? "" : "S");
    }
    // how a task can go into the main branch, as the program names them
    readonly property var mergeWays: [
        { id: "commits", name: "ITS COMMITS", text: "The task's own commits, one after another, as if they were made there" },
        { id: "one", name: "ONE COMMIT", text: "Everything in one commit with the task's title. If it has only one, that one keeps its own message" },
        { id: "merge", name: "MERGE COMMIT", text: "Its commits on a line beside it, and a \"Merge branch\" commit that joins them" }
    ]
    // an account's Claude limits: { text, high, seen, windows }, the windows for LimitBar; none without a Claude login
    function limits(account: string): var {
        clock.date;
        if (!config?.accounts?.[account]?.claude)
            return { text: "", high: false, seen: "", windows: [] };
        const l = config.limits?.[account], now = Date.now() / 1000;
        const left = s => s >= 2 * 86400 ? Math.floor(s / 86400) + "D" : (s >= 3600 ? Math.floor(s / 3600) + "H " : "") + Math.floor(s % 3600 / 60) + "M";
        const windows = [["5H", "5 HOURS", 5 * 3600, l?.five_hour], ["WEEK", "WEEK", 7 * 86400, l?.seven_day]].filter(w => w[3]).map(([short, name, length, w]) => {
            const known = w.resets_at > now;
            return { short: short, name: name, known: known, used: w.used, high: known && w.used >= 80, old: now - w.seen > 3600,
                resets: known ? "RESETS IN " + left(w.resets_at - now) : "RESET SINCE", passed: Math.max(0, Math.min(1, 1 - (w.resets_at - now) / length)) };
        });
        if (windows.length === 0)
            return { text: "LIMITS SHOW AFTER THE FIRST CHAT", high: false, seen: "", windows: [] };
        const since = ago(new Date(Math.max(...[l.five_hour, l.seven_day].filter(w => w).map(w => w.seen)) * 1000).toISOString());
        const seen = "SEEN " + since + (since === "JUST NOW" ? "" : " AGO");
        return {
            text: [...windows.map(w => w.known ? w.short + " " + w.used + "% · " + w.resets : w.short + " " + w.resets), seen].join("   ·   "),
            high: windows.some(w => w.high), seen: seen, windows: windows
        };
    }
    function project(path: string): var {
        return { name: path.split("/").pop(), path: path.replace(/^~(?=\/|$)/, Quickshell.env("HOME")) };
    }
}
