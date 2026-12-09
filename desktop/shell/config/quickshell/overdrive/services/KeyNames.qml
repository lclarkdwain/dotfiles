pragma Singleton
// How a key is written on a key cap: Hyprland's names for symbols and arrows become the symbols
import QtQuick
import Quickshell

Singleton {
    readonly property var pretty: ({
            mouse_down: "WHEEL ↓",
            mouse_up: "WHEEL ↑",
            page_down: "PGDN",
            page_up: "PGUP",
            super_l: "SUPER",
            grave: "`",
            backslash: "\\",
            slash: "/",
            minus: "-",
            equal: "=",
            comma: ",",
            period: ".",
            escape: "ESC",
            delete: "DEL",
            backspace: "BKSP",
            up: "↑",
            down: "↓",
            left: "←",
            right: "→"
        })

    // one combo ("SUPER + Grave") as its caps; a numbered bind is its modifier plus 1-9
    function caps(combo, numbered) {
        const parts = combo.split("+").map(k => k.trim()).filter(k => k !== "").map(k => pretty[k.toLowerCase()] || k.toUpperCase()).filter((k, i, all) => k !== all[i - 1]);
        if (numbered)
            parts.push("1-9");
        return parts;
    }
}
