// A waveform round a circle's rim as radial ticks, each reaching out by its band's level; mirrored so the bass
// sits at the sides and the treble at the top and bottom. The tip of a tall tick turns coral. Rebuild with:
//   /usr/lib/qt6/bin/qsb --glsl "100 es,120,150" --hlsl 50 --msl 12 -o rimwave.frag.qsb rimwave.frag
#version 440

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 px;
    float inner;
    float reach;
    float ticks;
    vec4 lv0;
    vec4 lv1;
    vec4 lv2;
    vec4 lv3;
    vec4 lv4;
    vec4 lv5;
    vec4 lv6;
    vec4 tone;
    vec4 peak;
};

const float PI = 3.14159265;

float level(int i) {
    int q = i / 4, k = i - q * 4;
    vec4 v = q == 0 ? lv0 : q == 1 ? lv1 : q == 2 ? lv2 : q == 3 ? lv3 : q == 4 ? lv4 : q == 5 ? lv5 : lv6;
    return k == 0 ? v.x : k == 1 ? v.y : k == 2 ? v.z : v.w;
}

void main() {
    vec2 d = (qt_TexCoord0 - 0.5) * px;
    float r = length(d);
    if (r < inner - 1.0 || r > inner + reach + 1.0) {
        fragColor = vec4(0.0);
        return;
    }
    float a = atan(d.y, d.x);
    // the nearest tick, and how far this pixel sits across it
    float step = 2.0 * PI / ticks;
    float idx = floor(a / step + 0.5);
    float across = abs(a - idx * step) * r;
    if (across > 1.4) {
        fragColor = vec4(0.0);
        return;
    }
    // 0 at the sides, 1 at the top and bottom, through 28 bands with a blend between neighbours
    float ta = idx * step;
    float f = abs(sin(ta)) * 27.0;
    int b = int(floor(f));
    float lv = mix(level(b), level(min(b + 1, 27)), f - float(b));
    float len = 2.0 + lv * reach;
    float along = r - inner;
    if (along < 0.0 || along > len) {
        fragColor = vec4(0.0);
        return;
    }
    float edge = 1.0 - smoothstep(0.7, 1.4, across);
    // the top 3px of a tall tick in coral
    bool tip = lv > 0.55 && along > len - 3.0;
    vec4 c = tip ? peak : tone;
    float alpha = edge * (0.35 + 0.65 * lv) * c.a;
    fragColor = vec4(c.rgb * alpha, alpha) * qt_Opacity;
}
