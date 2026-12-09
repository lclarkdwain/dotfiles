pragma Singleton
// Security posture for the desktop HUD: listening ports and new listeners, firewall/SSH/failed units, auth events
// and failures, update age, secure boot, root encryption and arch-audit CVEs. Polls only while something views it.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    readonly property bool active: viewers > 0

    // [{ proto, port, addr, proc, scope, ephemeral }], scope "LOCAL" (loopback), "LINK" (link-local) or "EXPOSED";
    // ephemeral marks a UDP socket on a port the kernel handed out (a browser's WebRTC or QUIC), not a service
    property var ports: []
    readonly property int exposed: ports.filter(p => p.scope === "EXPOSED" && !p.ephemeral).length

    // established TCP connections leaving this machine, grouped by process, most connections first:
    // [{ proc, count, remotes: ["160.79.104.10:443", ...], lan, unusual, rx, tx (B/s, TCP only), fresh }];
    // fresh counts remote addresses the process did not talk to in the first scan of this shell run
    property var connections: []
    property int connectionCount: 0
    // per socket bytes from the last scan, for the rates; the addresses each process talked to at first
    property var sockets: null
    property real socketsAt: 0
    property var knownDest: null
    // remote ports that are ordinary for a desktop: web, DNS over TLS, mail, IMAP
    readonly property var usualPorts: [80, 443, 853, 465, 587, 993]

    // active firewall service name, or "" when none runs
    property string firewall: ""
    property bool sshd: false
    property int failedUnits: 0
    property bool postureReady: false
    // when the posture was last read, "hh:mm"
    property string checkedAt: ""

    // arch-audit: installed packages with known CVEs, and how many of them an update fixes
    property bool auditInstalled: false
    property int vulnerable: 0
    property int fixable: 0
    property bool auditReady: false
    // when arch-audit last started, ms since epoch; it reruns on a posture check once this is 6 hours old
    property real auditAt: 0

    // [{ time, source, text, failed }], newest last
    property var auth: []
    // failed sudo, login, SSH and polkit attempts in the last 24 hours
    property int authFailures: 0
    // when the last full system upgrade started, ms since epoch; 0 when unknown
    property real lastUpgrade: 0
    // secure boot: 1 on, 0 off, -1 not reported; whether / sits on a dm-crypt device
    property int secureBoot: -1
    property bool rootEncrypted: false

    // non-local TCP listeners missing from the first scan of this shell run: [{ port, proc, since }]
    property var newListeners: []
    property var baseline: null

    // "127.0.0.1:631", "[::1]:631", "*:5353", "[fe80::1]%wlp9s0:546" -> { addr, port, scope }
    function parseLocal(s) {
        const colon = s.lastIndexOf(":");
        const addr = s.slice(0, colon).replace(/^\[|\](%.*)?$/g, "").replace(/%.*$/, "");
        const scope = /^(127\.|::1$|localhost)/.test(addr) ? "LOCAL" : /^fe80/i.test(addr) ? "LINK" : "EXPOSED";
        return { addr: addr === "*" ? "0.0.0.0" : addr, port: parseInt(s.slice(colon + 1)), scope: scope };
    }

    // the ephemeral port range, then ss -Htulnp: "tcp LISTEN 0 4096 127.0.0.1:631 0.0.0.0:* users:(("cupsd",pid=1,fd=7))"
    Process {
        id: ss
        command: ["sh", "-c", "cat /proc/sys/net/ipv4/ip_local_port_range; ss -Htulnp"]
        stdout: StdioCollector {
            onStreamFinished: {
                const seen = {};
                const out = [];
                const lines = text.trim().split("\n");
                const range = (lines.shift() || "").trim().split(/\s+/).map(Number);
                for (const line of lines) {
                    const f = line.trim().split(/\s+/);
                    if (f.length < 5)
                        continue;
                    const l = root.parseLocal(f[4]);
                    const proc = (line.match(/users:\(\("([^"]+)"/) || [0, ""])[1];
                    const key = f[0] + l.port + l.scope + proc;
                    if (seen[key] || isNaN(l.port))
                        continue;
                    seen[key] = true;
                    const ephemeral = f[0] === "udp" && range.length === 2 && l.port >= range[0] && l.port <= range[1];
                    out.push({ proto: f[0].toUpperCase(), port: l.port, addr: l.addr, proc: proc, scope: l.scope, ephemeral: ephemeral });
                }
                // exposed services first, then by port
                const rank = { EXPOSED: 0, LINK: 1, LOCAL: 2 };
                root.ports = out.sort((a, b) => a.ephemeral - b.ephemeral || rank[a.scope] - rank[b.scope] || a.port - b.port);

                const watched = out.filter(p => p.proto === "TCP" && p.scope !== "LOCAL");
                const keyOf = p => p.port + "/" + p.proc;
                if (!root.baseline) {
                    root.baseline = watched.map(keyOf);
                    return;
                }
                const time = Qt.formatTime(new Date(), "hh:mm");
                root.newListeners = watched.filter(p => !root.baseline.includes(keyOf(p))).map(p => {
                    const was = root.newListeners.find(n => n.port + "/" + n.proc === keyOf(p));
                    return { port: p.port, proc: p.proc, since: was ? was.since : time };
                });
            }
        }
    }

    // ss -Htnpi state established: "0 0 192.168.1.5:45726 35.190.46.17:443 users:(("zen",pid=1,fd=14))", then an
    // indented line of TCP info carrying bytes_acked and bytes_received
    Process {
        id: established
        command: ["ss", "-Htnpi", "state", "established"]
        stdout: StdioCollector {
            onStreamFinished: {
                const now = Date.now();
                const dt = (now - root.socketsAt) / 1000;
                const prev = root.sockets;
                const cur = {};
                const byProc = {};
                const first = !root.knownDest;
                const known = root.knownDest || {};
                let total = 0;
                let g = null, key = "";
                for (const line of text.split("\n")) {
                    if (/^\s/.test(line)) {
                        if (!g)
                            continue;
                        const sent = +((line.match(/bytes_acked:(\d+)/) || [0, 0])[1]);
                        const got = +((line.match(/bytes_received:(\d+)/) || [0, 0])[1]);
                        cur[key] = { sent: sent, got: got };
                        // a socket new since the last scan carried all its bytes in this interval
                        if (prev && dt > 0) {
                            const was = prev[key] || { sent: 0, got: 0 };
                            g.tx += Math.max(0, sent - was.sent) / dt;
                            g.rx += Math.max(0, got - was.got) / dt;
                        }
                        g = null;
                        continue;
                    }
                    const f = line.trim().split(/\s+/);
                    if (f.length < 4)
                        continue;
                    const peer = root.parseLocal(f[3]);
                    if (peer.scope === "LOCAL" || isNaN(peer.port))
                        continue;
                    total++;
                    const proc = (line.match(/users:\(\("([^"]+)"/) || [0, "(system)"])[1];
                    const addr = peer.addr.replace(/^::ffff:/, "");
                    g = byProc[proc] || (byProc[proc] = { proc: proc, count: 0, remotes: [], lan: false, unusual: false, rx: 0, tx: 0, fresh: 0, newAddrs: [] });
                    key = f[2] + ">" + f[3];
                    g.count++;
                    const remote = (addr.includes(":") ? "[" + addr + "]" : addr) + ":" + peer.port;
                    if (!g.remotes.includes(remote))
                        g.remotes.push(remote);
                    if (/^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|fd|fe80)/i.test(addr))
                        g.lan = true;
                    if (!root.usualPorts.includes(peer.port))
                        g.unusual = true;
                    const dest = proc + "|" + addr;
                    if (first)
                        known[dest] = true;
                    else if (!known[dest] && !g.newAddrs.includes(addr)) {
                        g.newAddrs.push(addr);
                        g.fresh++;
                    }
                }
                root.knownDest = known;
                root.sockets = cur;
                root.socketsAt = now;
                root.connectionCount = total;
                root.connections = Object.values(byProc).sort((a, b) => (b.rx + b.tx) - (a.rx + a.tx) || b.count - a.count);
            }
        }
    }

    // key=value lines; system and user failed units both count. nftables.service is a oneshot that exits
    // once the rules are loaded, so it counts when it ran this boot and succeeded; ufw and firewalld stay running.
    Process {
        id: posture
        command: ["sh", "-c", "for s in ufw firewalld; do systemctl is-active -q $s && echo fw=$s; done;"
            + " [ \"$(systemctl show nftables -p Result -p ExecMainStatus --value | paste -sd,)\" = success,0 ]"
            + " && [ \"$(systemctl show nftables -p ExecMainExitTimestampMonotonic --value)\" != 0 ] && echo fw=nftables;"
            + " systemctl is-active -q sshd && echo ssh=1;"
            + " echo failed=$(( $(systemctl --failed --plain --no-legend | wc -l) + $(systemctl --user --failed --plain --no-legend | wc -l) ));"
            + " command -v arch-audit >/dev/null && echo audit=1;"
            + " echo lastup=$(tac /var/log/pacman.log 2>/dev/null | grep -m1 'starting full system upgrade' | cut -c2-25);"
            + " echo authfail=$(journalctl --since -24h --no-pager -o cat -t sudo -t sshd -t login -t su -t unix_chkpwd -t polkitd -t sddm-helper 2>/dev/null"
            + " | grep -Eic 'fail|incorrect|denied|invalid user|not in sudoers|refused');"
            + " echo sb=$(od -An -t u1 -j4 -N1 /sys/firmware/efi/efivars/SecureBoot-8be4df61-93ca-11d2-aa0d-00e098032b8c 2>/dev/null | tr -d ' ');"
            + " lsblk -s -no TYPE \"$(findmnt -no SOURCE / | sed 's/\\[.*//')\" 2>/dev/null | grep -q crypt && echo crypt=1"]
        stdout: StdioCollector {
            onStreamFinished: {
                const kv = {};
                for (const line of text.trim().split("\n")) {
                    const eq = line.indexOf("=");
                    if (eq > 0)
                        kv[line.slice(0, eq)] = line.slice(eq + 1);
                }
                root.firewall = kv.fw || "";
                root.sshd = kv.ssh === "1";
                root.failedUnits = parseInt(kv.failed) || 0;
                root.auditInstalled = kv.audit === "1";
                // "2026-12-06T15:56:19+0800": Date wants the offset as +08:00
                const up = Date.parse((kv.lastup || "").replace(/([+-]\d\d)(\d\d)$/, "$1:$2"));
                root.lastUpgrade = isNaN(up) ? 0 : up;
                root.authFailures = parseInt(kv.authfail) || 0;
                root.secureBoot = kv.sb === "1" ? 1 : kv.sb === "0" ? 0 : -1;
                root.rootEncrypted = kv.crypt === "1";
                root.postureReady = true;
                root.checkedAt = Qt.formatTime(new Date(), "hh:mm");
                if (root.auditInstalled && Date.now() - root.auditAt > 6 * 3600 * 1000) {
                    root.auditAt = Date.now();
                    audit.running = true;
                }
            }
        }
    }

    // arch-audit asks security.archlinux.org, so it runs at most every 6 hours (see auditAt); -q prints one package per line
    Process {
        id: audit
        command: ["sh", "-c", "echo all=$(arch-audit -q 2>/dev/null | wc -l); echo fix=$(arch-audit -qu 2>/dev/null | wc -l)"]
        stdout: StdioCollector {
            onStreamFinished: {
                const all = text.match(/all=(\d+)/);
                const fix = text.match(/fix=(\d+)/);
                root.vulnerable = all ? parseInt(all[1]) : 0;
                root.fixable = fix ? parseInt(fix[1]) : 0;
                root.auditReady = true;
            }
        }
    }

    // sudo commands, polkit and login decisions, SSH; session open/close noise is dropped
    Process {
        running: root.active
        // each start replays the backlog, so begin from empty
        onRunningChanged: if (running) root.auth = []
        command: ["journalctl", "-f", "-n", "60", "-o", "short-iso", "--no-hostname", "--no-pager",
            "-t", "sudo", "-t", "polkitd", "-t", "sshd", "-t", "login", "-t", "su", "-t", "sddm-helper", "-t", "unix_chkpwd"]
        stdout: SplitParser {
            onRead: line => {
                // "2026-11-30T12:00:01+08:00 sudo[123]: user : TTY=pts/1 ; PWD=/x ; USER=root ; COMMAND=/usr/bin/pacman -Syu"
                const m = line.match(/^\S*T(\d\d:\d\d)\S*\s+([\w-]+)(?:\[\d+\])?:\s*(.*)$/);
                if (!m || /session (opened|closed)/.test(m[3]))
                    return;
                // the login manager logs every step of the PAM conversation; keep starts and failures
                if (m[2] === "sddm-helper" && !/^Starting .*session|fail|denied|incorrect/i.test(m[3]))
                    return;
                // polkitd also logs its own start-up and agent registrations; keep the authentication decisions
                if (m[2] === "polkitd" && !/authenticat|fail|denied/i.test(m[3]))
                    return;
                const failed = /fail|incorrect|denied|invalid|not in sudoers|refused/i.test(m[3]);
                const cmd = m[3].match(/COMMAND=(.*)$/);
                const text = cmd ? cmd[1].replace(/^\/usr\/s?bin\//, "")
                    : /^Starting .*session/.test(m[3]) ? "desktop session started"
                    : m[3].replace(/^pam_unix\([^)]*\):\s*/, "");
                const last = root.auth[root.auth.length - 1];
                if (last && last.source === m[2].toUpperCase() && last.text === text)
                    return;
                root.auth = root.auth.concat([{ time: m[1], source: m[2].toUpperCase(), text: text, failed: failed }]).slice(-12);
            }
        }
    }

    Timer {
        interval: 5000
        running: root.active
        repeat: true
        triggeredOnStart: true
        onTriggered: {
            ss.running = true;
            established.running = true;
        }
    }

    Timer {
        interval: 30000
        running: root.active
        repeat: true
        triggeredOnStart: true
        onTriggered: posture.running = true
    }

}
