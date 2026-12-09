// Tears an item into tinted, shifted horizontal bands whose colours split apart, with blocks knocked out
// of place; progress 0 is untouched, 1 is gone. Held frames, never a smooth slide. Rebuild with:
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
    if (uv.x < 0.0 || uv.x > 1.0 || uv.y < 0.0 || uv.y > 1.0)
        return vec4(0.0);
    return texture(source, uv);
}

float lum(vec4 c) {
    return max(c.r, max(c.g, c.b));
}

void main() {
    // held frames: the pattern jumps between six states rather than sliding
    float frame = floor(clamp(progress, 0.0, 1.0) * 6.0 + 0.5);
    float p = frame / 6.0;
    vec2 uv = qt_TexCoord0;
    if (p <= 0.0) {
        fragColor = texture(source, uv) * qt_Opacity;
        return;
    }

    float rows = 8.0 + floor(hash(frame) * 14.0);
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
    vec2 u = vec2(uv.x - floor(dir * lean * p * reach / 2.0) * 2.0 / px.x, uv.y);

    // blocks knocked sideways out of their band
    vec2 cell = floor(uv * vec2(9.0, rows * 2.0));
    if (hash(cell.x * 7.0 + cell.y * 31.0 + frame * 3.0) < 0.07 * p)
        u.x += floor((hash(cell.y + frame * 5.0) - 0.5) * 60.0) / px.x;

    // the channels pull apart: a coral ghost one way, a cyan one the other
    float split = floor((torn ? 7.0 : 3.0) * p + 1.0) / px.x;
    vec4 c = sampleAt(u);
    vec4 warm = sampleAt(u - vec2(split, 0.0));
    vec4 cold = sampleAt(u + vec2(split, 0.0));
    vec3 ghosts = max(tintB.rgb * lum(warm), tintA.rgb * lum(cold));
    float ghostA = max(warm.a, cold.a);

    // torn bands recolour by brightness: text and lines take the tint, dark fills stay dark
    vec3 body = torn ? tint.rgb * lum(c) : c.rgb;
    c = vec4(max(body, ghosts), max(c.a, ghostA));

    // hairline debris: a few one-pixel rows drawn in blocky runs past the content
    float row = floor(uv.y * px.y);
    if (hash(row + frame * 13.0) < 0.012 * p) {
        vec4 d = sampleAt(vec2(floor(uv.x * 7.0) / 7.0 + 0.07, uv.y));
        c = max(c, vec4(tint.rgb, 1.0) * step(0.4, lum(d)));
    }

    fragColor = c * qt_Opacity;
}
