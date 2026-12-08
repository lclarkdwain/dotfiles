// About this system and the shell
import QtQuick
import Quickshell
import Quickshell.Io
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root
    loading: probe.running

    property var info: ({})

    Component.onCompleted: probe.running = true

    // one "key<TAB>value" line per fact
    Process {
        id: probe
        command: ["sh", "-c", [
            ". /etc/os-release; printf 'OS\\t%s\\n' \"$PRETTY_NAME\"",
            "printf 'KERNEL\\t%s\\n' \"$(uname -r)\"",
            "printf 'HOST\\t%s\\n' \"$(cat /proc/sys/kernel/hostname)\"",
            "printf 'CPU\\t%s\\n' \"$(sed -n 's/^model name[^:]*: //p' /proc/cpuinfo | head -n1)\"",
            "printf 'GPU\\t%s\\n' \"$(lspci 2>/dev/null | sed -n 's/.*\\(VGA\\|3D\\)[^:]*: //p' | paste -sd ';' | sed 's/;/  \\/\\/  /g')\"",
            "printf 'MEMORY\\t%s\\n' \"$(awk '/MemTotal/ {printf \"%.1f GB\", $2/1048576}' /proc/meminfo)\"",
            "printf 'HYPRLAND\\t%s\\n' \"$(hyprctl version | head -n1 | cut -d' ' -f2)\"",
            "printf 'QUICKSHELL\\t%s\\n' \"$(qs --version | head -n1 | cut -d' ' -f2)\"",
            "printf 'PACKAGES\\t%s\\n' \"$(pacman -Qq 2>/dev/null | wc -l)\""
        ].join("; ")]
        stdout: StdioCollector {
            onStreamFinished: {
                const i = {};
                for (const l of text.trim().split("\n")) {
                    const [k, v] = l.split("\t");
                    i[k] = v;
                }
                root.info = i;
            }
        }
    }

    Row {
        spacing: 16

        Rectangle {
            width: 84
            height: 64
            color: Theme.surface
            border.color: Theme.line

            TornText {
                anchors.centerIn: parent
                text: "OD//"
                font.family: Theme.text
                font.pixelSize: 28
                font.bold: true
                font.letterSpacing: 2
            }
        }

        Column {
            anchors.verticalCenter: parent.verticalCenter
            spacing: 2

            Text {
                text: "OVERDRIVE"
                color: Theme.head
                font.family: Theme.ui
                font.pixelSize: 26
                font.bold: true
                font.letterSpacing: 3
            }

            Note { text: "QUICKSHELL DESKTOP FOR HYPRLAND  //  " + Redact.mask(Telemetry.user.toUpperCase() + " @ " + (root.info.HOST || "").toUpperCase()) }
        }
    }

    SettingsSection {
        title: "SYSTEM"

        Repeater {
            model: ["OS", "KERNEL", "CPU", "GPU", "MEMORY", "PACKAGES", "HYPRLAND", "QUICKSHELL"]

            SettingRow {
                required property string modelData
                label: modelData
                description: root.info[modelData] || "..."
            }
        }
    }

    SettingsSection {
        title: "FILES"

        SettingRow { label: "SHELL SETTINGS"; description: "~/.config/overdrive/shell.json  (this window writes it)" }
        SettingRow { label: "SCHEMES"; description: "~/.config/overdrive/schemes  (run overdrive theme render after editing one)" }
        SettingRow { label: "HYPRLAND"; description: "~/.config/hypr/  (your overrides: hypr/user/)" }
    }
}
