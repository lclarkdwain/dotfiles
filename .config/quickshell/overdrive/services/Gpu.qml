pragma Singleton
// GPU load, temperature and memory while something shows them: NVIDIA through nvidia-smi, AMD through amdgpu's
// sysfs files. NVIDIA wins when both are present; among AMD cards, the one with the most VRAM (the discrete one).
// Never wakes a sleeping GPU: it checks the PCI runtime power state first, because nvidia-smi and amdgpu's sysfs
// reads would both bring the card out of D3.
// Glance viewers (the desktop HUD) also never keep an awake card from sleeping: each read resets its idle timer,
// so they get load and temperature only when the card cannot sleep anyway, i.e. runtime power management is off
// or it is the boot GPU driving the displays.
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    property int glanceViewers: 0
    // power/control is "auto" when the card may suspend itself, "on" when it stays awake regardless
    property bool canSleep: false
    // whether load, temp and memory are being kept current
    readonly property bool polling: present && !sleeping && (viewers > 0 || !canSleep)
    property string name: ""
    property string device: ""
    property string vendor: ""
    // amdgpu: the card's hwmon directory, for the edge temperature
    property string hwmon: ""
    property bool bootVga: false
    property bool sleeping: false
    property int load: 0
    property int temp: 0
    property int memUsed: 0
    property int memTotal: 0
    property var history: []
    readonly property bool present: device !== ""

    // Prints vendor, device path, hwmon path and the lspci name, one per line
    Process {
        id: find
        running: true
        command: ["sh", "-c", `
            for d in /sys/bus/pci/drivers/nvidia/0000:*; do
                [ -e "$d" ] && { printf 'nvidia\\n%s\\n\\n\\n' "$d"; exit; }
            done
            best= max=-1
            for d in /sys/bus/pci/drivers/amdgpu/0000:*; do
                [ -e "$d" ] || continue
                v=$(cat "$d/mem_info_vram_total" 2>/dev/null || echo 0)
                [ "$v" -gt "$max" ] && { max=$v; best=$d; }
            done
            [ -n "$best" ] || exit 0
            printf 'amd\\n%s\\n%s\\n%s\\n' "$best" "$(ls -d "$best"/hwmon/hwmon* 2>/dev/null | head -n1)" \\
                "$(lspci -vmm -s "\${best##*/}" 2>/dev/null | sed -n 's/^Device:[[:space:]]*//p')"
        `]
        stdout: StdioCollector {
            onStreamFinished: {
                const p = text.split("\n");
                if (p.length < 2 || !p[1])
                    return;
                root.vendor = p[0];
                root.hwmon = p[2] || "";
                // "Navi 44 [Radeon RX 9050 / 9060 XT]" -> "Radeon RX 9050 / 9060 XT"
                const m = (p[3] || "").match(/\[([^\]]+)\]/);
                root.name = m ? m[1] : (p[3] || "");
                root.device = p[1];
            }
        }
    }

    FileView {
        id: vga
        path: root.device ? root.device + "/boot_vga" : ""
        onLoaded: root.bootVga = text().trim() === "1"
    }

    FileView {
        id: control
        path: root.device ? root.device + "/power/control" : ""
        // the boot GPU drives the displays, so it stays awake whatever power/control says
        onLoaded: root.canSleep = text().trim() === "auto" && !root.bootVga
    }

    FileView {
        id: power
        path: root.device ? root.device + "/power/runtime_status" : ""
        onLoaded: {
            root.sleeping = text().trim() === "suspended";
            if (root.polling)
                (root.vendor === "amd" ? amd : smi).running = true;
        }
    }

    Process {
        id: smi
        command: ["nvidia-smi", "--query-gpu=utilization.gpu,temperature.gpu,memory.used,memory.total,name", "--format=csv,noheader,nounits"]
        stdout: StdioCollector {
            onStreamFinished: {
                const p = text.trim().split(",").map(s => s.trim());
                if (p.length < 5)
                    return;
                root.load = +p[0];
                root.temp = +p[1];
                root.memUsed = +p[2];
                root.memTotal = +p[3];
                root.name = p[4].replace(/^NVIDIA\s+/, "");
            }
        }
    }

    // Load %, VRAM used and total in bytes, edge temperature in millidegrees
    Process {
        id: amd
        command: ["sh", "-c", 'cat "$1/gpu_busy_percent" "$1/mem_info_vram_used" "$1/mem_info_vram_total" "$2/temp1_input"', "sh", root.device, root.hwmon]
        stdout: StdioCollector {
            onStreamFinished: {
                const p = text.trim().split("\n").map(s => +s);
                if (p.length < 3)
                    return;
                root.load = p[0];
                root.memUsed = Math.round(p[1] / 1048576);
                root.memTotal = Math.round(p[2] / 1048576);
                if (p.length > 3)
                    root.temp = Math.round(p[3] / 1000);
            }
        }
    }

    Timer {
        interval: root.viewers > 0 ? 2500 : 5000
        repeat: true
        running: (root.viewers > 0 || root.glanceViewers > 0) && root.present
        triggeredOnStart: true
        onTriggered: {
            vga.reload();
            control.reload();
            power.reload();
            if (root.viewers > 0)
                root.history = root.history.concat([root.sleeping ? 0 : root.load]).slice(-60);
        }
    }
}
