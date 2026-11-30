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

    readonly property var players: Mpris.players.values
    // the picked player, else the first one playing, else the first one
    readonly property var player: players.length === 0 ? null : players.find(p => pick !== "" && p.dbusName === pick) ?? players.find(p => p.isPlaying) ?? players[0]
    readonly property bool playing: player !== null && player.isPlaying

    function fmt(s) {
        s = Math.max(0, Math.floor(s || 0));
        return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
    }

    Process {
        running: root.viewers > 0 && root.playing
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
