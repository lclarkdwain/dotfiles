// A short electric burst over part of an item (band: x from, x to, as fractions; the rest is untouched):
// thin slivers jolted apart and shaken, coral and cyan pulled apart, hard blocks punched through and
// one-pixel sparks. across 0 tears vertically (slivers jump up and down), 1 horizontally (slices shoved
// sideways). Held frames, sharp edges. Rebuild with:
//   /usr/lib/qt6/bin/qsb --glsl "100 es,120,150" --hlsl 50 --msl 12 -o zap.frag.qsb zap.frag
#version 440

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float progress;
    float seed;
    vec2 px;
    vec2 band;
    float across;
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
    vec2 uv = qt_TexCoord0;
    float frame = floor(clamp(progress, 0.0, 1.0) * 7.0);
    if (progress <= 0.0 || progress >= 1.0) {
        fragColor = texture(source, uv) * qt_Opacity;
        return;
    }
    // the burst fades by held frames, with one late kick
    float s = frame == 5.0 ? 0.7 : 1.0 - frame / 7.0;
    if (uv.x < band.x || uv.x > band.y) {
        fragColor = texture(source, uv) * qt_Opacity;
        return;
    }
    float w = s;
    bool h = across > 0.5;

    // the torn part shakes
    vec2 shake = vec2(floor((hash(frame * 3.0) - 0.5) * 6.0), floor((hash(frame * 5.0) - 0.5) * 4.0)) / px;

    // slivers a few pixels across, each jolted along the tear; a quarter of them jump far
    float sw = 2.0 + floor(hash(frame + 1.0) * 5.0);
    float col = floor((h ? uv.y * px.y : uv.x * px.x) / sw);
    float far = hash(col * 1.7 + frame * 11.0) < 0.25 ? 3.0 : 1.0;
    float span = h ? 0.35 * px.x * (band.y - band.x) + 8.0 : 0.18 * px.y;
    float jolt = floor((hash(col + frame * 17.0) - 0.5) * 2.0 * span * far * w);
    vec2 u = uv + shake + (h ? vec2(jolt / px.x, 0.0) : vec2(0.0, jolt / px.y));

    // coral pulled one way, cyan the other, along the tear
    vec2 split = (h ? vec2(1.0 / px.x, 0.0) : vec2(0.0, 1.0 / px.y)) * floor(2.0 + 5.0 * w);
    vec4 c = sampleAt(u);
    vec4 up = sampleAt(u + split);
    vec4 down = sampleAt(u - split);
    vec3 rgb = max(c.rgb, max(tintB.rgb * lum(up), tintA.rgb * lum(down)));
    float a = max(c.a, max(up.a, down.a));

    // hard blocks: solid tint or the content inverted
    vec2 cell = floor(uv * px / vec2(10.0, 5.0));
    float b = hash(cell.x * 7.0 + cell.y * 31.0 + frame * 3.0);
    if (b < 0.06 * w) {
        rgb = b < 0.03 * w ? tintA.rgb : tintB.rgb;
        a = 1.0;
    } else if (b < 0.1 * w && a > 0.0) {
        rgb = vec3(a) - rgb;
    }

    // sparks: one-pixel hairlines across a run of slivers, and thin vertical bolts
    float row = floor(uv.y * px.y);
    if (hash(row + frame * 7.0) < 0.05 * w && hash(floor(col / 4.0) + frame) < 0.5) {
        rgb = vec3(1.0);
        a = 1.0;
    }
    float x1 = floor(uv.x * px.x);
    if (hash(x1 + frame * 31.0) < 0.012 * w) {
        rgb = tintA.rgb;
        a = 1.0;
    }

    fragColor = vec4(rgb, a) * qt_Opacity;
}
