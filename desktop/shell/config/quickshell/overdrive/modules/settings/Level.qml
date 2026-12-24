// A settings slider over [0, max]: whole numbers for pixels, two decimals otherwise; never below min
import QtQuick
import qs.components

Slider {
    property real current: 0
    property real min: 0
    property real max: 1
    property bool whole: false
    signal picked(real value)

    wheel: false
    width: 260
    height: 14
    count: 30
    // whole numbers move by one, or by a round step where the range is long
    step: whole ? (max > 500 ? 25 : max > 100 ? 5 : 1) / max * 100 : 5
    value: current / max * 100
    onMoved: v => {
        const raw = Math.max(min, v / 100 * max);
        picked(whole ? Math.round(raw) : Math.round(raw * 100) / 100);
    }
}
