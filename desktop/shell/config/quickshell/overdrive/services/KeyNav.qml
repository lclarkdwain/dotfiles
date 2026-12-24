pragma Singleton
// Finding and focusing controls for keyboard use. A control takes part by having navigable: true
import QtQuick
import Quickshell

Singleton {
    // the visible controls under item, in reading order
    function collect(item: Item): var {
        const out = [];
        const walk = i => {
            for (const c of i.children) {
                if (!c.visible)
                    continue;
                if (c.navigable === true)
                    out.push(c);
                walk(c);
            }
        };
        if (item)
            walk(item);
        return out;
    }

    function within(item: Item, ancestor: Item): bool {
        for (let i = item; i; i = i.parent)
            if (i === ancestor)
                return true;
        return false;
    }

    // enough to tell that a rebuilt list holds the same control again
    function sign(item: Item): string {
        return String(item).split("(")[0] + "|" + (item.text || "");
    }

    function focus(item: Item): void {
        if (item.takeFocus)
            item.takeFocus();
        else
            item.forceActiveFocus(Qt.TabFocusReason);
        show(item);
    }

    // scroll every view around the item until it shows, clear of what is pinned to the top
    function show(item: Item): void {
        for (let i = item; i.parent; i = i.parent) {
            const f = i.parent.parent;
            if (!f || f.contentItem !== i.parent || f.contentY === undefined)
                continue;
            const y = item.mapToItem(f.contentItem, 0, 0).y;
            const room = Math.min(40, Math.max(0, (f.height - item.height) / 2));
            const low = y + item.height + room - f.height;
            const high = y - room - f.topMargin;
            const to = f.contentY > high ? high : f.contentY < low ? low : f.contentY;
            f.contentY = Math.max(-f.topMargin, Math.min(Math.max(-f.topMargin, f.contentHeight - f.height), to));
        }
    }
}
