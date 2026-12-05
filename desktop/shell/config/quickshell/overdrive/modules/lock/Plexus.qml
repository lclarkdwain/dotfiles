// Anchored rewiring network behind the vault; the input box's caps join it as nodes while it is assembled
import QtQuick
import qs.theme

Canvas {
    id: root

    renderTarget: Canvas.FramebufferObject
    renderStrategy: Canvas.Cooperative

    required property var auth
    required property var stats
    // where the waves start: the vault's centre
    property point origin: Qt.point(width / 2, height / 2)

    // the input box's end caps, and how far from the centre the vault reaches
    property point capL
    property point capR
    property real reach: 400
    property bool live: false

    property var nodes: []
    // nodes before this index are anchors; the two after it are the caps
    property int anchorCount: 0
    property var links: []
    property var packets: []
    property var wave: null
    property real last: 0
    property var capFlash: [0, 0]
    property real floodAt: 0
    property real lastSpawn: 0
    // the unlock's progress, 0..1; the green network surges near the end
    property real opening: 0

    onLiveChanged: live ? plant() : uproot()

    // Canvas reads "#aarrggbb" as "#rrggbbaa", so hand it rgba() strings
    function rgba(c, a) {
        return `rgba(${Math.round(c.r * 255)},${Math.round(c.g * 255)},${Math.round(c.b * 255)},${a === undefined ? c.a : a})`;
    }

    function shock(red) {
        wave = { t: Date.now(), red };
    }

    function away(n) {
        return Math.hypot(n.ax - origin.x, n.ay - origin.y);
    }

    // jittered honeycomb anchors; nodes only wobble a few px around them
    function build() {
        const sp = 132, out = [];
        let seed = 41;
        const rnd = () => (seed = seed * 16807 % 2147483647) / 2147483647;
        for (let gy = 0; gy * sp * 0.86 < height + sp; gy++)
            for (let gx = 0; gx * sp < width + sp; gx++) {
                const x = gx * sp + (gy % 2 ? sp / 2 : 0) + (rnd() - 0.5) * 60;
                const y = gy * sp * 0.86 + (rnd() - 0.5) * 50;
                if (x > -20 && x < width + 20 && y > -20 && y < height + 20)
                    out.push({ ax: x, ay: y, x, y, ph: rnd() * 6.28, lit: 0, tint: false, nb: [] });
            }
        out.forEach((a, i) => {
            a.nb = out.map((b, j) => [j, Math.hypot(a.ax - b.ax, a.ay - b.ay)]).filter(p => p[0] !== i && p[1] < 240).sort((p, q) => p[1] - q[1]).slice(0, 6).map(p => p[0]);
        });
        anchorCount = out.length;
        for (const side of [-1, 1])
            out.push({ cap: true, side, ax: 0, ay: 0, x: 0, y: 0, ph: 0, lit: 0, tint: false, nb: [] });
        nodes = out;
        links = [];
        packets = [];
    }

    onWidthChanged: if (width > 0 && height > 0) build()
    onHeightChanged: if (width > 0 && height > 0) build()

    function placeCaps() {
        if (!nodes.length)
            return;
        const pts = [capL, capR];
        for (let i = 0; i < 2; i++) {
            const n = nodes[anchorCount + i];
            n.ax = n.x = pts[i].x;
            n.ay = n.y = pts[i].y;
        }
    }

    // grow a staggered trunk and branches out of each cap through the anchors
    function plant() {
        if (!nodes.length)
            return;
        placeCaps();
        const now = Date.now();
        for (let s = 0; s < 2; s++) {
            const ci = anchorCount + s, cap = nodes[ci], side = cap.side;
            const beyond = j => (nodes[j].ax - origin.x) * side > Math.abs(cap.ax - origin.x) - 10;
            cap.nb = nodes.slice(0, anchorCount).map((n, j) => [j, Math.hypot(n.ax - cap.ax, n.ay - cap.ay)]).filter(p => beyond(p[0]) && p[1] < 260).sort((p, q) => p[1] - q[1]).slice(0, 5).map(p => p[0]);
            // a two-node trunk leaning sideways: outward along x, little up or down, a bit of noise
            const trunk = [ci], used = new Set([ci]);
            const sideways = (h, j) => side * (nodes[j].ax - h.ax) - 1.2 * Math.abs(nodes[j].ay - cap.ay) + Math.random() * 40;
            while (trunk.length < 3) {
                const h = nodes[trunk[trunk.length - 1]];
                const next = h.nb.filter(j => !used.has(j) && side * (nodes[j].ax - h.ax) > 0).sort((a, b) => sideways(h, b) - sideways(h, a));
                if (!next.length)
                    break;
                trunk.push(next[0]);
                used.add(next[0]);
            }
            for (let k = 0; k + 1 < trunk.length; k++) {
                links.push({ a: trunk[k], b: trunk[k + 1], c: -1, tree: true, phase: "grow", t: now + k * 150, dur: 380 });
                if (k === 0 || Math.random() > 0.5)
                    continue;
                const free = nodes[trunk[k]].nb.filter(j => !used.has(j) && side * (nodes[j].ax - nodes[trunk[k]].ax) > 0);
                if (!free.length)
                    continue;
                const j = free[Math.floor(Math.random() * free.length)];
                used.add(j);
                links.push({ a: trunk[k], b: j, c: -1, tree: true, phase: "grow", t: now + (k + 0.6) * 150, dur: 380 });
            }
        }
    }

    // the box came apart: every tree wire reels back into its home node
    function uproot() {
        const now = Date.now();
        for (const l of links)
            if (l.tree && l.phase !== "retract") {
                l.phase = "retract";
                l.t = now;
                l.dur = 350;
            }
    }

    // access granted: the other wires reel in and green wires run from each tree's tips sideways to that side's edge
    function flood() {
        const now = Date.now();
        for (const l of links)
            if (!l.tree && l.phase !== "retract") {
                l.phase = "retract";
                l.t = now + Math.random() * 200;
                l.dur = 300 + Math.random() * 250;
            }
        packets = [];
        const kids = new Map(), lit = new Set();
        for (const l of links)
            if (l.tree && l.phase !== "retract") {
                if (!kids.has(l.a))
                    kids.set(l.a, []);
                kids.get(l.a).push(l.b);
                lit.add(l.a);
                lit.add(l.b);
            }
        for (let s = 0; s < 2; s++) {
            const cap = anchorCount + s, side = nodes[cap].side;
            const edge = j => side < 0 ? nodes[j].ax < 70 : nodes[j].ax > width - 70;
            // the tree's tips: nodes it reaches that grow nothing further
            const tips = [], stack = [cap], seen = new Set([cap]);
            while (stack.length) {
                const i = stack.pop(), next = (kids.get(i) || []).filter(j => !seen.has(j));
                if (!next.length && i !== cap)
                    tips.push(i);
                next.forEach(j => {
                    seen.add(j);
                    stack.push(j);
                });
            }
            if (!tips.length)
                tips.push(cap);
            // a step costs its length, plus a lot for moving up or down and more for doubling back
            const cost = (i, j) => {
                const dx = side * (nodes[j].ax - nodes[i].ax), dy = Math.abs(nodes[j].ay - nodes[i].ay);
                return Math.hypot(dx, dy) + 1.6 * dy + (dx < 0 ? 400 : 0) + Math.random() * 20;
            };
            tips.forEach((tip, n) => {
                // cheapest route (Dijkstra) to an anchor on this side's edge
                const dist = new Map([[tip, 0]]), from = new Map([[tip, -1]]), done = new Set();
                let goal = -1;
                while (goal < 0) {
                    let i = -1, best = Infinity;
                    for (const [k, d] of dist)
                        if (!done.has(k) && d < best) {
                            best = d;
                            i = k;
                        }
                    if (i < 0)
                        break;
                    done.add(i);
                    if (edge(i)) {
                        goal = i;
                        break;
                    }
                    for (const j of nodes[i].nb) {
                        const d = best + cost(i, j);
                        if (!dist.has(j) || d < dist.get(j)) {
                            dist.set(j, d);
                            from.set(j, i);
                        }
                    }
                }
                if (goal < 0)
                    return;
                const path = [];
                for (let i = goal; i !== -1; i = from.get(i))
                    path.unshift(i);
                for (let k = 0; k + 1 < path.length; k++) {
                    links.push({ a: path[k], b: path[k + 1], c: -1, tree: true, phase: "grow", t: now + k * 90 + n * 30, dur: 220 });
                    // merge into a branch that already lit this node
                    if (lit.has(path[k + 1]) && k + 1 < path.length - 1)
                        break;
                    lit.add(path[k + 1]);
                }
            });
        }
        floodAt = now;
    }

    // each keystroke: a packet out of each cap along its tree
    function pulse() {
        for (let s = 0; s < 2; s++) {
            const l = links.find(m => m.tree && m.a === anchorCount + s && m.phase === "hold");
            if (l)
                packets.push({ link: l, k: 0, dir: 1, out: true, coral: false });
        }
    }

    Timer {
        interval: 33
        running: root.visible && root.nodes.length > 0
        repeat: true
        onTriggered: root.requestPaint()
    }

    function ease(t) {
        return t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2;
    }

    // true if a and b are already wired together, either way round
    function wired(a, b, skip) {
        return links.some(l => l !== skip && ((l.a === a && (l.b === b || l.c === b)) || (l.a === b && (l.b === a || l.c === a))));
    }

    // a neighbour of a that nothing wires to it yet
    function pick(a, skip) {
        const free = nodes[a].nb.filter(j => j !== skip.b && !wired(a, j, skip));
        return free.length ? free[Math.floor(Math.random() * free.length)] : -1;
    }

    // where the free end of a wire is right now
    function tip(l, now) {
        const A = nodes[l.a], B = nodes[l.b], k = Math.max(0, Math.min(1, (now - l.t) / l.dur));
        if (l.phase === "grow")
            return { x: A.x + (B.x - A.x) * ease(k), y: A.y + (B.y - A.y) * ease(k), attached: k >= 1 };
        if (l.phase === "retract")
            return { x: B.x + (A.x - B.x) * ease(k), y: B.y + (A.y - B.y) * ease(k), attached: false };
        if (l.phase === "swing") {
            // swing the end round the home node to the new target
            const C = nodes[l.c], e = ease(k);
            const a0 = Math.atan2(B.y - A.y, B.x - A.x), a1 = Math.atan2(C.y - A.y, C.x - A.x);
            let da = a1 - a0;
            da = Math.atan2(Math.sin(da), Math.cos(da));
            const r0 = Math.hypot(B.x - A.x, B.y - A.y), r1 = Math.hypot(C.x - A.x, C.y - A.y);
            // sag mid-swing
            const r = (r0 + (r1 - r0) * e) * (1 - 0.18 * Math.sin(Math.PI * e));
            return { x: A.x + Math.cos(a0 + da * e) * r, y: A.y + Math.sin(a0 + da * e) * r, attached: false };
        }
        return { x: B.x, y: B.y, attached: true };
    }

    function step(now, dt, want, busy, speed) {
        for (const l of links) {
            if (now - l.t < l.dur)
                continue;
            if (l.phase === "grow" || l.phase === "swing") {
                if (l.phase === "swing") {
                    l.b = l.c;
                    l.c = -1;
                }
                l.phase = "hold";
                l.t = now;
                l.dur = busy ? 400 + Math.random() * 700 : 2200 + Math.random() * 4800;
            } else if (l.phase === "hold" && l.tree) {
                // the box's wires hold until it comes apart
                l.t = now;
            } else if (l.phase === "hold") {
                const c = pick(l.a, l);
                if (c >= 0) {
                    l.c = c;
                    l.phase = "swing";
                    l.dur = busy ? 380 : 700 + Math.random() * 300;
                } else {
                    l.dur = 1000;
                }
                l.t = now;
            } else if (l.phase === "retract") {
                l.gone = true;
            }
        }
        links = links.filter(l => !l.gone);

        // grow new wires out of an anchor, or pull spare ones back into it; tree wires are not counted
        const alive = links.filter(l => !l.tree && l.phase !== "retract").length;
        if (alive < want) {
            const a = Math.floor(Math.random() * anchorCount), b = pick(a, { b: -1 });
            if (b >= 0)
                links.push({ a, b, c: -1, phase: "grow", t: now, dur: 500 });
        } else if (alive > want + 4) {
            const l = links.find(l => !l.tree && l.phase === "hold");
            if (l) {
                l.phase = "retract";
                l.t = now;
                l.dur = 500;
            }
        }

        // packets hop wire to wire at nodes; ones leaving a cap prefer outward tree wires
        const held = links.filter(l => l.phase === "hold");
        for (const p of packets) {
            const l = p.link;
            if (!links.includes(l)) {
                p.gone = true;
                continue;
            }
            const A = nodes[l.a], T = tip(l, now);
            const len = Math.max(20, Math.hypot(T.x - A.x, T.y - A.y));
            p.k += p.dir * speed * dt / len;
            if (p.k <= 1 && p.k >= 0)
                continue;
            const at = p.k > 1 ? (T.attached ? l.b : -1) : l.a;
            if (at >= anchorCount)
                capFlash[at - anchorCount] = now;
            let next = at < 0 ? [] : held.filter(m => m !== l && (m.a === at || m.b === at));
            if (p.out) {
                const outward = next.filter(m => m.tree && away(nodes[m.a === at ? m.b : m.a]) > away(nodes[at]));
                if (outward.length)
                    next = outward;
                else
                    p.out = false;
            }
            if (next.length) {
                const m = next[Math.floor(Math.random() * next.length)];
                p.link = m;
                p.dir = m.a === at ? 1 : -1;
                p.k = m.a === at ? 0 : 1;
            } else {
                p.dir = -p.dir;
                p.k = Math.max(0, Math.min(1, p.k));
            }
        }
        packets = packets.filter(p => !p.gone);
        const wantPackets = Math.min(30, 6 + Math.round(stats.net.length ? stats.net[stats.net.length - 1] * 3 : 0));
        const plain = held.filter(l => !l.tree);
        if (packets.length < wantPackets && plain.length)
            packets.push({ link: plain[Math.floor(Math.random() * plain.length)], k: 0, dir: 1, coral: Math.random() < 0.2 });
        else if (packets.length > wantPackets + 4)
            packets.shift();
    }

    onPaint: {
        const g = getContext("2d");
        const now = Date.now();
        const dt = last ? Math.min(0.1, (now - last) / 1000) : 0.033;
        last = now;
        const cpu = stats.cpu.length ? stats.cpu[stats.cpu.length - 1] : 10;
        const net = stats.net.length ? stats.net[stats.net.length - 1] : 1;
        const red = auth.denied, busy = auth.busy;
        const want = auth.granted ? 0 : Math.round(26 + cpu * 0.9);
        const speed = Math.min(320, 50 + net * 30) * (busy ? 2.5 : 1);
        const w = wave, wr = w ? (now - w.t) * 1.1 : -1;
        if (w && wr > Math.max(width, height))
            wave = null;

        for (let i = 0; i < anchorCount; i++) {
            const p = nodes[i];
            p.x = p.ax + Math.sin(now / 900 + p.ph) * 2.5;
            p.y = p.ay + Math.cos(now / 1100 + p.ph) * 2.5;
        }
        placeCaps();
        for (const p of nodes) {
            p.lit = 0;
            p.tint = false;
        }
        step(now, dt, want, busy, speed);

        g.clearRect(0, 0, width, height);
        const cyan = Theme.accent, coral = Theme.glitch, alert = Theme.alert;
        // the box's colour: tree wires, their nodes and the packets they send out
        const won = auth.granted;
        const tone = won ? auth.success : red ? alert : busy ? Theme.sign.power : cyan;
        // the surge: every green wire flares as the branches reach the edges
        const surge = won ? Math.max(0, 1 - Math.abs(opening - 0.8) / 0.08) : 0;
        // green packets keep leaving the caps while the branches spread
        if (won && opening < 0.75 && now - (lastSpawn || 0) > 70) {
            lastSpawn = now;
            for (let s = 0; s < 2; s++)
                for (const l of links.filter(m => m.tree && m.a === anchorCount + s && m.phase === "hold"))
                    packets.push({ link: l, k: 0, dir: 1, out: true, coral: false });
        }
        const base = 0.18 + cpu / 100 * 0.3;
        const tips = new Map();
        for (const l of links) {
            if (l.phase === "grow" && now < l.t)
                continue;
            const A = nodes[l.a], T = tip(l, now);
            tips.set(l, T);
            A.lit = 1;
            A.tint = A.tint || l.tree;
            if (T.attached) {
                nodes[l.b].lit = 1;
                nodes[l.b].tint = nodes[l.b].tint || l.tree;
            }
            const hot = w ? Math.max(0, 1 - Math.abs(Math.hypot((A.x + T.x) / 2 - origin.x, (A.y + T.y) / 2 - origin.y) - wr) / 70) : 0;
            const moving = l.phase === "swing" || l.phase === "grow";
            if (hot > 0.05)
                g.strokeStyle = rgba(w.red ? alert : cyan, 0.3 + hot * 0.7);
            else if (l.tree)
                g.strokeStyle = rgba(tone, Math.min(1, (moving ? 0.75 : 0.55) + surge * 0.45));
            else
                g.strokeStyle = rgba(red ? alert : moving ? Theme.fg : Theme.muted, moving ? base + 0.15 : base);
            g.lineWidth = hot > 0.05 ? 1.4 : l.tree ? 1 + surge * 0.8 : 1;
            g.beginPath();
            g.moveTo(A.x, A.y);
            g.lineTo(T.x, T.y);
            g.stroke();
            // the loose end of a swinging wire carries a small connector
            if (!T.attached && l.phase !== "retract") {
                g.fillStyle = rgba(l.tree ? tone : red ? alert : cyan, 0.9);
                g.fillRect(T.x - 2, T.y - 2, 4, 4);
            }
        }

        // packets with a short tail, so they read as moving rather than blinking
        for (const p of packets) {
            const l = p.link, A = nodes[l.a], T = tips.get(l) || tip(l, now);
            const dx = T.x - A.x, dy = T.y - A.y, len = Math.max(20, Math.hypot(dx, dy));
            const k0 = Math.max(0, Math.min(1, p.k)), k1 = Math.max(0, Math.min(1, p.k - p.dir * 14 / len));
            const col = red ? alert : p.out ? tone : p.coral ? coral : cyan;
            g.strokeStyle = rgba(col, 0.35);
            g.lineWidth = 2;
            g.beginPath();
            g.moveTo(A.x + dx * k1, A.y + dy * k1);
            g.lineTo(A.x + dx * k0, A.y + dy * k0);
            g.stroke();
            g.fillStyle = rgba(col, 1);
            g.fillRect(A.x + dx * k0 - 1.5, A.y + dy * k0 - 1.5, 3, 3);
        }

        g.lineWidth = 1;
        for (let i = 0; i < anchorCount; i++) {
            const p = nodes[i], on = p.lit > 0;
            const col = p.tint ? tone : red ? alert : Theme.fg;
            g.strokeStyle = on ? rgba(col, 0.7) : rgba(Theme.dim, 0.5);
            g.beginPath();
            g.moveTo(p.ax - 4, p.ay);
            g.lineTo(p.ax + 4, p.ay);
            g.moveTo(p.ax, p.ay - 4);
            g.lineTo(p.ax, p.ay + 4);
            g.stroke();
            if (on) {
                g.fillStyle = rgba(col, 1);
                const s = p.tint ? 4 : 3;
                g.fillRect(p.x - s / 2, p.y - s / 2, s, s);
            }
        }

        // a cap that a packet just reached throws a small square ring
        for (let s = 0; s < 2; s++) {
            const k = (now - capFlash[s]) / 400;
            if (k < 0 || k > 1 || !live)
                continue;
            const c = nodes[anchorCount + s], r = 4 + k * 14;
            g.strokeStyle = rgba(tone, 1 - k);
            g.lineWidth = 1;
            g.strokeRect(c.x - r, c.y - r, r * 2, r * 2);
        }
    }
}
