// The world-time zones set in Settings, with each one's time now; offsets come from date(1) since QML has no
// time zones, and are read again on the hour for DST
import QtQuick
import Quickshell.Io
import qs.services

Item {
    id: root

    required property date now
    readonly property var zones: Config.clock.zones.map(tz => tz.split("/").pop().replace(/_/g, " ").toUpperCase())
    // minutes east of UTC: local first, then each zone (null: unknown zone)
    property var offsets: []

    // false until date(1) has answered, or for a zone it doesn't know
    function known(i) {
        return offsets.length > 0 && offsets[i + 1] !== null && offsets[i + 1] !== undefined;
    }
    function zoneDate(i) {
        const off = offsets[i + 1] ?? 0;
        return new Date(now.getTime() + (off - (offsets[0] ?? 0)) * 60000);
    }
    // the zone's calendar day against ours: -1 yesterday, 1 tomorrow
    function dayShift(d) {
        return Math.round((Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) - Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())) / 86400000);
    }

    Component.onCompleted: zoneProc.running = true
    onZonesChanged: zoneProc.running = true
    onNowChanged: if (now.getMinutes() === 0 && now.getSeconds() === 0)
        zoneProc.running = true

    Process {
        id: zoneProc
        // an unknown TZ silently reads as UTC, so check the zone exists first
        command: ["sh", "-c", 'date +%z; for z; do if [ -e "/usr/share/zoneinfo/$z" ]; then TZ="$z" date +%z; else echo none; fi; done', "sh"].concat(Config.clock.zones)
        stdout: StdioCollector {
            onStreamFinished: {
                const mins = s => {
                    const m = /([+-])(\d\d)(\d\d)/.exec(s);
                    return m ? (m[1] === "-" ? -1 : 1) * (Number(m[2]) * 60 + Number(m[3])) : null;
                };
                root.offsets = text.trim().split("\n").map(mins);
            }
        }
    }
}
