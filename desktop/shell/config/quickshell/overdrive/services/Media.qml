pragma Singleton
// MPRIS players, the one in focus, and cava levels while something shows them
import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Services.Mpris

Singleton {
    id: root

    // dbusName of the player picked in the dashboard; "" or a player that quit falls back below
    property string pick: ""
    // set by the desktop card and media panel while they are on screen
    property int viewers: 0
    property var levels: []

    // for the border visualiser: how far the bass rises above its recent average, 0..1, so each hit stands out
    // and the borders settle between hits; quick to rise, slower to fall
    property real pulse: 0
    property real bassAvg: 0
    property real loud: 0
    onLevelsChanged: {
        if (!Config.bar.visualiserBorders || levels.length < 8) {
            pulse = 0;
            loud = 0;
            return;
        }
        // overall loudness for the lane meter: quick to rise, slower to fall
        const all = Math.min(1, levels.reduce((a, b) => a + b, 0) / levels.length / 100 * 1.1);
        loud += (all - loud) * (all > loud ? 0.3 : 0.07);
        const e = levels.slice(0, 8).reduce((a, b) => a + b, 0) / 800, d = Math.max(0, e - bassAvg);
        pulse += (Math.min(1, d / 0.12) - pulse) * (d / 0.12 > pulse ? 0.6 : 0.2);
        bassAvg += (e - bassAvg) * 0.04;
    }

    readonly property var players: Mpris.players.values
    // the one that played last, so the play key resumes it after a pause
    property string last: ""
    readonly property var active: players.find(p => p.isPlaying) ?? null
    onActiveChanged: if (active)
        last = active.dbusName
    // the picked player, else the first one playing, else the last that played, else the first one
    readonly property var player: players.length === 0 ? null : players.find(p => pick !== "" && p.dbusName === pick) ?? active ?? players.find(p => p.dbusName === last) ?? players[0]
    readonly property bool playing: player !== null && player.isPlaying

    // mathematical bold, italic and similar letters (fake styling in titles) back to plain ones
    function plain(s) {
        let out = "";
        for (const ch of String(s || "")) {
            const cp = ch.codePointAt(0);
            if (cp >= 0x1D400 && cp <= 0x1D6A3) {
                const i = (cp - 0x1D400) % 52;
                out += String.fromCharCode(i < 26 ? 65 + i : 97 + i - 26);
            } else if (cp >= 0x1D7CE && cp <= 0x1D7FF) {
                out += String.fromCharCode(48 + (cp - 0x1D7CE) % 10);
            } else {
                out += ch;
            }
        }
        return out;
    }

    function fmt(s) {
        s = Math.max(0, Math.floor(s || 0));
        return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
    }

    Process {
        running: root.viewers > 0 && root.playing && !Toggles.gameMode
        command: ["cava", "-p", (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/cava/overdrive.conf"]
        stdout: SplitParser {
            onRead: data => root.levels = data.split(";").filter(s => s.length).map(Number)
        }
        onRunningChanged: if (!running) root.levels = []
    }

    // MPRIS only reports position on demand
    Timer {
        interval: 1000
        repeat: true
        running: root.viewers > 0 && root.playing
        onTriggered: root.player.positionChanged()
    }
}
