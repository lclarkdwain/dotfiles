// The HUD's DEV panel: pending repos as a board, each repo with up to `each` worktrees under it. Repos and rows at
// risk come first, then the most recently used. A row is at risk (warn) when it holds commits on no remote older
// than 3 days, or changes untouched for a day.
import QtQuick
import qs.components
import qs.services
import qs.theme

Column {
    id: root

    property color sign: Theme.sign.dev
    // the most rows the board shows, headings included
    property int limit: 12
    property int each: 4

    // seconds since epoch, re-read each minute so the ages move
    property real now: Date.now() / 1000
    Timer {
        interval: 60000
        running: true
        repeat: true
        onTriggered: root.now = Date.now() / 1000
    }

    function ago(t) {
        const d = Math.max(0, now - t);
        return !t ? "--" : d < 3600 ? Math.max(1, Math.round(d / 60)) + "M" : d < 86400 ? Math.round(d / 3600) + "H" : Math.round(d / 86400) + "D";
    }
    function atRisk(r) {
        return r.unpushed > 0 && now - r.oldest > 3 * 86400 || r.changed > 0 && now - r.used > 86400;
    }

    // [{ name, root, used, items }]: repos grouped by their shared .git, most recently used first
    readonly property var groups: {
        const by = {};
        for (const r of Worktrees.repos) {
            const top = r.common.replace(/\/\.git\/?$/, "").replace(/\.git$/, "");
            const g = by[r.common] || (by[r.common] = { name: top.split("/").pop(), root: top, used: 0, items: [] });
            g.items.push(r);
            g.used = Math.max(g.used, r.used);
        }
        for (const g of Object.values(by)) {
            g.items.sort((a, b) => root.atRisk(b) - root.atRisk(a) || b.used - a.used);
            g.risky = g.items.some(r => root.atRisk(r));
        }
        return Object.values(by).sort((a, b) => b.risky - a.risky || b.used - a.used);
    }
    readonly property int risky: Worktrees.repos.filter(r => atRisk(r)).length

    readonly property var board: {
        const rows = [];
        let hidden = 0;
        for (const g of groups) {
            if (rows.length + 2 > limit) {
                hidden += g.items.length;
                continue;
            }
            const shown = g.items.slice(0, Math.min(each, limit - rows.length - 1));
            hidden += g.items.length - shown.length;
            rows.push({ group: Redact.mask(g.name.toUpperCase()) + (g.items.length > shown.length ? "   " + shown.length + " OF " + g.items.length : "") });
            for (const r of shown) {
                // a worktree's folder usually repeats the repo's name: shop-wt-login -> LOGIN
                const label = r.path === g.root ? "MAIN" : r.name.startsWith(g.name + "-") ? r.name.slice(g.name.length + 1).replace(/^wt-/, "") : r.name;
                rows.push({
                    cells: [Redact.mask(label.toUpperCase()), Redact.mask(r.branch), r.changed ? String(r.changed) : "", r.unpushed ? String(r.unpushed) : "", r.behind ? String(r.behind) : "", root.ago(r.used)],
                    flag: root.atRisk(r)
                });
            }
        }
        return { rows: rows, hidden: hidden };
    }

    spacing: Tokens.s2

    HudTable {
        width: parent.width
        sign: root.sign
        // ● uncommitted files, ↑ commits on no remote, ↓ behind upstream
        columns: [{ head: "WORKTREE", w: 2 }, { head: "BRANCH", w: 3.9 }, { head: "●", w: 0.5, right: true }, { head: "↑", w: 0.5, right: true }, { head: "↓", w: 0.55, right: true }, { head: "USED", w: 0.6, right: true }]
        rows: root.board.rows
        empty: !Worktrees.ready ? "" : Worktrees.scanned > 0 ? "ALL CLEAN · NOTHING UNCOMMITTED OR UNPUSHED" : "NO REPOS FOUND · SET dev.roots IN shell.json"
    }

    Txt {
        visible: root.board.hidden > 0
        role: "caption"
        text: "+" + root.board.hidden + " MORE"
        color: Theme.muted
    }
}
