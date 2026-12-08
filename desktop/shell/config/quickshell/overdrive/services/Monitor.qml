pragma Singleton
// Everything the system monitor shows: per-thread CPU load and clocks, every temperature sensor, RAPL and
// battery power, memory and pressure, disks, networks, both GPUs, limits and throttling. Collects only while
// viewed. One long-lived sampler greps every file once a second, so a sample costs two forks, not dozens.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    readonly property bool active: viewers > 0
    readonly property int keep: 60

    // ---- found once at start
    property bool ready: false
    property string cpuModel: ""
    // per thread: { type: "P" | "E", core, maxFreq (MHz) }
    property var threadInfo: []
    // [{ group, label, path, crit }]
    property var sensors: []
    // { name, path }
    property var rapl: []
    property var disks: []
    property string battery: ""
    property string igpu: ""
    property int igpuMax: 0
    property string profilePath: ""
    property string fanPath: ""
    property var limits: ({})
    property string governor: ""
    property string epp: ""
    property string driver: ""
    property string nvidiaPath: ""
    property var files: []
    // longest first, so a name never matches as the prefix of a longer one
    readonly property var byLength: files.slice().sort((a, b) => b.length - a.length)

    // ---- live
    property var threads: []
    property int cpu: 0
    property int freqAvg: 0
    property var cpuHistory: []
    property var tempHistory: []
    property real ctxtRate: 0
    property real intrRate: 0
    property real forkRate: 0
    property int running: 0
    property int blocked: 0
    property int threadsTotal: 0
    property var load: [0, 0, 0]
    // [{ group, label, value, crit }]
    property var temps: []
    property int cpuTemp: 0
    // watts
    property var power: ({})
    property var powerHistory: []
    property var bat: ({})
    property string profile: ""
    property string fanMode: ""
    property var throttle: ({ pkg: 0, core: 0 })
    property var mem: ({})
    property var memHistory: []
    property var psi: ({})
    // [{ name, model, read, write, temp }]
    property var diskRates: []
    // [{ name, rx, tx }], plus totals and their history
    property var nets: []
    property real rx: 0
    property real tx: 0
    property var rxHistory: []
    property var txHistory: []
    property int igpuFreq: 0
    property string uptime: ""
    property var storage: []
    property int failed: 0
    property int failedUser: 0

    // the discrete GPU: only read while its own power state says it is awake, so the monitor never wakes it
    property bool gpuAsleep: false
    property var gpu: ({})
    property var gpuProcs: []
    property var gpuHistory: []

    property var last: null

    function push(list, v) {
        const out = list.concat([v]);
        return out.length > keep ? out.slice(out.length - keep) : out;
    }
    function bytes(b) {
        return b >= 1073741824 ? (b / 1073741824).toFixed(1) + " GB/s" : b >= 1048576 ? (b / 1048576).toFixed(1) + " MB/s" : b >= 1024 ? (b / 1024).toFixed(0) + " KB/s" : Math.round(b) + " B/s";
    }
    function gib(kb) {
        return (kb / 1048576).toFixed(1);
    }

    Process {
        id: discover
        running: true
        command: ["sh", "-c", `
            c=/sys/devices/system/cpu
            echo "model=$(sed -n 's/^model name[[:space:]]*:[[:space:]]*//p' /proc/cpuinfo | head -n1)"
            p=$(cat /sys/bus/event_source/devices/cpu_core/cpus 2>/dev/null)
            for d in $(ls -d $c/cpu[0-9]* | sort -V); do
                n=\${d##*cpu}
                echo "thread=$n|$(cat $d/topology/core_id)|$(($(cat $d/cpufreq/cpuinfo_max_freq) / 1000))|$d/cpufreq/scaling_cur_freq"
            done
            echo "pcores=$p"
            for h in /sys/class/hwmon/hwmon*; do
                name=$(cat $h/name)
                case $name in
                coretemp) for l in $h/temp*_label; do echo "sensor=CPU|$(cat $l)|\${l%_label}_input|$(cat \${l%_label}_crit 2>/dev/null)"; done ;;
                nvme) m=$(cat $h/device/model 2>/dev/null | sed 's/[[:space:]]*$//'); for l in $h/temp*_label; do echo "sensor=NVME|$m $(cat $l)|\${l%_label}_input|$(cat \${l%_label}_crit 2>/dev/null)"; done ;;
                spd5118) echo "sensor=MEMORY|DIMM|$h/temp1_input|$(cat $h/temp1_crit 2>/dev/null)" ;;
                acpitz) echo "sensor=BOARD|ACPI|$h/temp1_input|" ;;
                esac
            done
            for r in /sys/class/powercap/intel-rapl:0 /sys/class/powercap/intel-rapl:0:*; do
                [ -r $r/energy_uj ] && echo "rapl=$(cat $r/name)|$r/energy_uj"
            done
            for b in /sys/class/power_supply/BAT*; do [ -e $b ] && echo "battery=$b" && break; done
            for g in /sys/class/drm/card[0-9]; do
                [ -e $g/gt_act_freq_mhz ] && echo "igpu=$g|$(cat $g/gt_RP0_freq_mhz 2>/dev/null || cat $g/gt_max_freq_mhz)" && break
            done
            for d in /sys/bus/pci/drivers/nvidia/0000:*; do [ -e $d ] && echo "nvidia=$d" && break; done
            [ -e /sys/firmware/acpi/platform_profile ] && echo "profile=/sys/firmware/acpi/platform_profile"
            for f in /sys/bus/platform/devices/VPC*/fan_mode; do [ -e $f ] && echo "fan=$f"; done
            for a in /sys/class/firmware-attributes/*/attributes; do
                for k in ppt_pl1_spl ppt_pl2_sppt gpu_nv_ctgp cpu_temp gpu_temp; do
                    [ -r $a/$k/current_value ] && echo "limit=$k|$(cat $a/$k/current_value)"
                done
            done
            for d in /sys/block/nvme*n[0-9] /sys/block/sd[a-z]; do
                [ -e $d ] && echo "disk=\${d##*/}|$(cat $d/device/model 2>/dev/null | sed 's/[[:space:]]*$//')"
            done
            echo "governor=$(cat $c/cpu0/cpufreq/scaling_governor)"
            echo "epp=$(cat $c/cpu0/cpufreq/energy_performance_preference 2>/dev/null)"
            echo "driver=$(cat $c/cpu0/cpufreq/scaling_driver)"
        `]
        stdout: StdioCollector {
            onStreamFinished: {
                const threads = [], sensors = [], rapl = [], disks = [], limits = {};
                let pcores = "";
                for (const line of text.split("\n")) {
                    const i = line.indexOf("=");
                    if (i < 0)
                        continue;
                    const k = line.slice(0, i), v = line.slice(i + 1), f = v.split("|");
                    if (k === "model") root.cpuModel = v.replace(/\(R\)|\(TM\)/g, "").replace(/\s+/g, " ").trim();
                    else if (k === "thread") threads.push({ n: +f[0], core: +f[1], maxFreq: +f[2], path: f[3] });
                    else if (k === "pcores") pcores = v;
                    else if (k === "sensor") sensors.push({ group: f[0], label: f[1].trim(), path: f[2], crit: f[3] ? Math.round(+f[3] / 1000) : 0 });
                    else if (k === "rapl") rapl.push({ name: f[0], path: f[1] });
                    else if (k === "battery") root.battery = v;
                    else if (k === "igpu") { root.igpu = f[0]; root.igpuMax = +f[1]; }
                    else if (k === "nvidia") root.nvidiaPath = v;
                    else if (k === "profile") root.profilePath = v;
                    else if (k === "fan") root.fanPath = v;
                    else if (k === "limit") limits[f[0]] = +f[1];
                    else if (k === "disk") disks.push({ name: f[0], model: f[1] });
                    else if (k === "governor") root.governor = v;
                    else if (k === "epp") root.epp = v;
                    else if (k === "driver") root.driver = v;
                }
                // P-cores are listed as ranges, "0-11"; the rest are E-cores
                const inP = n => !pcores || pcores.split(",").some(r => { const [a, b] = r.split("-").map(Number); return n >= a && n <= (b ?? a); });
                root.threadInfo = threads.map(t => ({ type: inP(t.n) ? "P" : "E", core: t.core, maxFreq: t.maxFreq, path: t.path }));
                // two DIMM sensors report alike; number them
                let dimm = 0;
                root.sensors = sensors.map(s => s.label === "DIMM" ? Object.assign(s, { label: "DIMM " + (++dimm) }) : s);
                root.rapl = rapl;
                root.disks = disks;
                root.limits = limits;
                const fl = root.threadInfo.map(t => t.path).concat(root.sensors.map(s => s.path), rapl.map(r => r.path));
                if (root.battery)
                    for (const k of ["status", "capacity", "power_now", "energy_now", "energy_full", "energy_full_design", "cycle_count"])
                        fl.push(root.battery + "/" + k);
                if (root.igpu)
                    fl.push(root.igpu + "/gt_act_freq_mhz");
                if (root.nvidiaPath)
                    fl.push(root.nvidiaPath + "/power/runtime_status");
                if (root.profilePath)
                    fl.push(root.profilePath);
                if (root.fanPath)
                    fl.push(root.fanPath);
                fl.push("/sys/devices/system/cpu/cpu0/thermal_throttle/package_throttle_count");
                for (let n = 0; n < root.threadInfo.length; n++)
                    fl.push("/sys/devices/system/cpu/cpu" + n + "/thermal_throttle/core_throttle_count");
                root.files = fl.concat(["/proc/stat", "/proc/meminfo", "/proc/loadavg", "/proc/uptime", "/proc/pressure/cpu", "/proc/pressure/memory", "/proc/pressure/io", "/proc/diskstats", "/proc/net/dev"]);
                root.ready = true;
            }
        }
    }

    Process {
        id: sampler
        running: root.active && root.ready
        command: ["sh", "-c", "while :; do grep -sH '' \"$@\"; echo @end; sleep 1; done", "sh", ...root.files]
        stdout: SplitParser {
            splitMarker: "@end\n"
            onRead: data => root.parse(data)
        }
    }

    function parse(data) {
        // each line is "file:content"; names can hold ':' (intel-rapl:0, PCI addresses), so match known names
        const byFile = {};
        let f = "";
        for (const line of data.split("\n")) {
            if (!(f && line.startsWith(f + ":")))
                f = byLength.find(n => line.startsWith(n + ":")) || "";
            if (f)
                (byFile[f] = byFile[f] || []).push(line.slice(f.length + 1));
        }
        const one = f => (byFile[f] || [""])[0].trim();
        const now = Date.now();
        const prev = last;
        const dt = prev ? (now - prev.t) / 1000 : 1;
        const cur = { t: now };

        // CPU: per-thread busy share between samples
        const stat = byFile["/proc/stat"] || [];
        cur.cpu = {};
        let ctxt = 0, intr = 0, forks = 0;
        for (const l of stat) {
            const f = l.split(/\s+/);
            if (f[0].startsWith("cpu")) {
                const v = f.slice(1, 9).map(Number);
                cur.cpu[f[0]] = { idle: v[3] + v[4], total: v.reduce((a, b) => a + b, 0) };
            } else if (f[0] === "ctxt") ctxt = +f[1];
            else if (f[0] === "intr") intr = +f[1];
            else if (f[0] === "processes") forks = +f[1];
            else if (f[0] === "procs_running") running = +f[1];
            else if (f[0] === "procs_blocked") blocked = +f[1];
        }
        cur.ctxt = ctxt;
        cur.intr = intr;
        cur.forks = forks;
        const busy = k => {
            const a = cur.cpu[k], b = prev && prev.cpu[k];
            if (!a || !b || a.total === b.total)
                return 0;
            return Math.round(100 * (1 - (a.idle - b.idle) / (a.total - b.total)));
        };
        if (prev) {
            ctxtRate = (ctxt - prev.ctxt) / dt;
            intrRate = (intr - prev.intr) / dt;
            forkRate = (forks - prev.forks) / dt;
        }
        let fsum = 0;
        threads = threadInfo.map((t, n) => {
            const fq = Math.round(+one(t.path) / 1000);
            fsum += fq;
            return { type: t.type, core: t.core, maxFreq: t.maxFreq, freq: fq, util: busy("cpu" + n) };
        });
        freqAvg = threads.length ? Math.round(fsum / threads.length) : 0;
        cpu = busy("cpu");
        cpuHistory = push(cpuHistory, cpu);

        // temperatures
        temps = sensors.map(s => ({ group: s.group, label: s.label, value: Math.round(+one(s.path) / 1000), crit: s.crit }));
        const pkg = temps.find(t => t.group === "CPU" && t.label.startsWith("Package"));
        cpuTemp = pkg ? pkg.value : 0;
        tempHistory = push(tempHistory, cpuTemp);

        // power: RAPL counters in µJ, wrapping at their max range (rare; a negative step is dropped)
        cur.rapl = {};
        const pw = {};
        for (const r of rapl) {
            cur.rapl[r.name] = +one(r.path);
            if (prev && prev.rapl && prev.rapl[r.name] !== undefined) {
                const d = cur.rapl[r.name] - prev.rapl[r.name];
                if (d >= 0)
                    pw[r.name] = d / 1e6 / dt;
            }
        }
        if (battery) {
            const b = k => one(battery + "/" + k);
            const full = +b("energy_full"), design = +b("energy_full_design");
            bat = {
                status: b("status"),
                capacity: +b("capacity"),
                watts: +b("power_now") / 1e6,
                health: design ? Math.round(100 * full / design) : 0,
                cycles: +b("cycle_count")
            };
        }
        power = pw;
        powerHistory = push(powerHistory, pw["package-0"] || 0);
        if (profilePath)
            profile = one(profilePath);
        if (fanPath)
            fanMode = one(fanPath);
        let core = 0;
        for (let n = 0; n < threadInfo.length; n++)
            core = Math.max(core, +one("/sys/devices/system/cpu/cpu" + n + "/thermal_throttle/core_throttle_count") || 0);
        throttle = { pkg: +one("/sys/devices/system/cpu/cpu0/thermal_throttle/package_throttle_count") || 0, core: core };

        // memory, kB
        const m = {};
        for (const l of byFile["/proc/meminfo"] || []) {
            const f = l.split(/[:\s]+/);
            m[f[0]] = +f[1];
        }
        mem = {
            total: m.MemTotal || 0,
            used: (m.MemTotal || 0) - (m.MemAvailable || 0),
            available: m.MemAvailable || 0,
            cached: (m.Cached || 0) + (m.SReclaimable || 0),
            buffers: m.Buffers || 0,
            shared: m.Shmem || 0,
            dirty: (m.Dirty || 0) + (m.Writeback || 0),
            swapTotal: m.SwapTotal || 0,
            swapUsed: (m.SwapTotal || 0) - (m.SwapFree || 0)
        };
        memHistory = push(memHistory, mem.total ? Math.round(100 * mem.used / mem.total) : 0);

        const la = one("/proc/loadavg").split(/\s+/);
        load = la.slice(0, 3).map(Number);
        threadsTotal = +(la[3] || "0/0").split("/")[1];
        const up = Math.floor(parseFloat(one("/proc/uptime")));
        uptime = Math.floor(up / 86400) + "d " + Math.floor(up % 86400 / 3600) + "h " + Math.floor(up % 3600 / 60) + "m";

        // pressure: the share of the last 10 s that some (or all) tasks waited on this resource
        const p = {};
        for (const kind of ["cpu", "memory", "io"]) {
            p[kind] = {};
            for (const l of byFile["/proc/pressure/" + kind] || []) {
                const f = l.split(/\s+/), a = f.find(x => x.startsWith("avg10="));
                p[kind][f[0]] = a ? +a.slice(6) : 0;
            }
        }
        psi = p;

        // disks: whole devices; sectors are 512 bytes
        cur.disk = {};
        for (const l of byFile["/proc/diskstats"] || []) {
            const f = l.trim().split(/\s+/);
            if (disks.some(d => d.name === f[2]))
                cur.disk[f[2]] = { rd: +f[5] * 512, wr: +f[9] * 512 };
        }
        diskRates = disks.map(d => {
            const a = cur.disk[d.name], b = prev && prev.disk && prev.disk[d.name];
            const t = temps.find(s => s.group === "NVME" && d.model && s.label.startsWith(d.model) && s.label.endsWith("Composite"));
            return { name: d.name, model: d.model, read: a && b ? Math.max(0, (a.rd - b.rd) / dt) : 0, write: a && b ? Math.max(0, (a.wr - b.wr) / dt) : 0, temp: t ? t.value : 0 };
        });

        // network, every interface but loopback
        cur.net = {};
        for (const l of (byFile["/proc/net/dev"] || []).slice(2)) {
            const [name, rest] = l.split(":");
            if (!rest || name.trim() === "lo")
                continue;
            const f = rest.trim().split(/\s+/).map(Number);
            cur.net[name.trim()] = { rx: f[0], tx: f[8] };
        }
        let rs = 0, ts = 0;
        const ns = [];
        for (const n in cur.net) {
            const a = cur.net[n], b = prev && prev.net && prev.net[n];
            const r = a && b ? Math.max(0, (a.rx - b.rx) / dt) : 0, t = a && b ? Math.max(0, (a.tx - b.tx) / dt) : 0;
            rs += r;
            ts += t;
            ns.push({ name: n, rx: r, tx: t, total: a.rx + a.tx });
        }
        // the busiest first, interfaces that never moved a byte left out
        nets = ns.filter(n => n.total > 0).sort((a, b) => (b.rx + b.tx) - (a.rx + a.tx) || b.total - a.total);
        rx = rs;
        tx = ts;
        rxHistory = push(rxHistory, rs);
        txHistory = push(txHistory, ts);

        if (igpu)
            igpuFreq = +one(igpu + "/gt_act_freq_mhz");
        if (nvidiaPath) {
            gpuAsleep = one(nvidiaPath + "/power/runtime_status") !== "active";
            if (!gpuAsleep && !smi.running && (now - (gpuAt || 0)) >= 2000) {
                gpuAt = now;
                smi.running = true;
            }
            if (gpuAsleep)
                gpuHistory = push(gpuHistory, 0);
        }

        last = cur;
    }

    property real gpuAt: 0
    Process {
        id: smi
        command: ["sh", "-c", "nvidia-smi --query-gpu=name,utilization.gpu,utilization.memory,temperature.gpu,memory.used,memory.total,power.draw,power.limit,clocks.gr,clocks.mem,clocks.max.gr,pstate,utilization.encoder,utilization.decoder,pcie.link.gen.current,pcie.link.width.current,driver_version --format=csv,noheader,nounits; echo @; nvidia-smi | sed -n '/Processes:/,$p'"]
        stdout: StdioCollector {
            onStreamFinished: {
                const [q, procs] = text.split("\n@\n");
                const f = (q || "").trim().split(",").map(s => s.trim());
                if (f.length < 17)
                    return;
                const n = s => isNaN(+s) ? 0 : +s;
                root.gpu = {
                    name: f[0].replace(/^NVIDIA\s+(GeForce\s+)?/, ""),
                    util: n(f[1]), memUtil: n(f[2]), temp: n(f[3]), memUsed: n(f[4]), memTotal: n(f[5]),
                    watts: n(f[6]), limit: n(f[7]), clock: n(f[8]), memClock: n(f[9]), maxClock: n(f[10]),
                    pstate: f[11], enc: n(f[12]), dec: n(f[13]), pcie: "GEN" + f[14] + " ×" + f[15], driver: f[16]
                };
                root.gpuHistory = root.push(root.gpuHistory, root.gpu.util);
                // "|    0   N/A  N/A    1234      G   /usr/bin/Hyprland      12MiB |"
                const out = [];
                for (const l of (procs || "").split("\n")) {
                    const m = l.match(/^\|\s+\d+\s+\S+\s+\S+\s+(\d+)\s+(\S+)\s+(.+?)\s+(\d+)MiB\s*\|$/);
                    if (m)
                        out.push({ pid: +m[1], type: m[2], name: m[3].split("/").pop(), mem: +m[4] });
                }
                root.gpuProcs = out.sort((a, b) => b.mem - a.mem);
            }
        }
    }

    // slow things: disk usage and failed services
    Process {
        id: slow
        command: ["sh", "-c", "df -h --output=target,used,size,pcent -x tmpfs -x devtmpfs -x efivarfs -x overlay | tail -n +2; echo @; systemctl --failed --no-legend --plain | wc -l; systemctl --user --failed --no-legend --plain | wc -l"]
        stdout: StdioCollector {
            onStreamFinished: {
                const [df, units] = text.split("\n@\n");
                // Btrfs subvolumes repeat a device; keep distinct sizes by shortest mount point
                const seen = {};
                for (const r of (df || "").trim().split("\n").map(l => l.trim().split(/\s+/))) {
                    if (r.length < 4)
                        continue;
                    const key = r[1] + r[2];
                    if (!seen[key] || r[0].length < seen[key][0].length)
                        seen[key] = r;
                }
                root.storage = Object.values(seen).sort((a, b) => a[0].localeCompare(b[0])).slice(0, 6).map(r => ({ mount: r[0], used: r[1], size: r[2], pct: parseInt(r[3]) }));
                const u = (units || "").trim().split("\n");
                root.failed = +u[0] || 0;
                root.failedUser = +u[1] || 0;
            }
        }
    }
    Timer {
        interval: 30000
        repeat: true
        running: root.active
        triggeredOnStart: true
        onTriggered: slow.running = true
    }
}
