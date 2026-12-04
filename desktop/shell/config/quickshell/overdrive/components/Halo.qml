// A dark halo cut around text (use as layer.effect), so it reads over a busy background such as the waveform
import QtQuick
import QtQuick.Effects
import qs.theme

MultiEffect {
    shadowEnabled: true
    shadowColor: Theme.bg
    shadowOpacity: 1
    shadowBlur: 0.45
    shadowScale: 1.06
    shadowHorizontalOffset: 0
    shadowVerticalOffset: 0
    blurMax: 8
}
