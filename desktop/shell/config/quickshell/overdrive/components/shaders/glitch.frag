// Tears an item into tinted, shifted horizontal bands; progress 0 is untouched, 1 is gone. Rebuild with:
//   /usr/lib/qt6/bin/qsb --glsl "100 es,120,150" --hlsl 50 --msl 12 -o glitch.frag.qsb glitch.frag
#version 440

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float progress;
    float seed;
    float dir;
    vec2 px;
    vec4 tintA;
    vec4 tintB;
};

layout(binding = 1) uniform sampler2D source;

float hash(float n) {
    return fract(sin(n * 12.9898 + seed * 78.233) * 43758.5453);
}

vec4 sampleAt(vec2 uv) {
    if (uv.x < 0.0 || uv.x > 1.0)
        return vec4(0.0);
    return texture(source, uv);
}

void main() {
    // held frames: the tear pattern changes in steps rather than sliding smoothly
    float frame = floor(clamp(progress, 0.0, 1.0) * 4.0 + 0.5);
    float p = frame / 4.0;
    vec2 uv = qt_TexCoord0;
    if (p <= 0.0) {
        fragColor = texture(source, uv) * qt_Opacity;
        return;
    }

    float rows = 10.0 + floor(hash(frame) * 12.0);
    float band = floor(uv.y * rows) + frame * 41.0;

    // bands drop out in random order as the tear deepens
    if (hash(band) < p * 1.1 - 0.15) {
        fragColor = vec4(0.0);
        return;
    }

    bool torn = hash(band + 3.0) < 0.25 + 0.4 * p;
    // the leading tint: coral while opening, cyan while closing
    bool lead = hash(band + 5.0) < 0.7;
    vec4 tint = (lead == (dir > 0.0)) ? tintB : tintA;

    // mostly in the direction of travel, now and then against it
    float lean = hash(band + 7.0) - 0.2;
    float reach = torn ? 70.0 : 10.0;
    float shift = floor(dir * lean * p * reach / 2.0) * 2.0 / px.x;
    vec2 u = vec2(uv.x - shift, uv.y);

    vec4 c = sampleAt(u);
    // every band recolours by brightness: text and lines take the tint, dark fills stay dark
    c = vec4(tint.rgb * max(c.r, max(c.g, c.b)), c.a);

    // hairline debris: a few one-pixel rows drawn in blocky runs past the content
    float row = floor(uv.y * px.y);
    if (hash(row + frame * 13.0) < 0.012 * p) {
        vec4 d = sampleAt(vec2(floor(uv.x * 7.0) / 7.0 + 0.07, uv.y));
        c = max(c, vec4(tint.rgb, 1.0) * step(0.4, max(d.r, max(d.g, d.b))));
    }

    fragColor = c * qt_Opacity;
}
