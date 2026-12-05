-- Workspace rules.
local d = require("defaults")

-- a lone tiled window, or a fullscreen one, on a normal workspace gets its own outer gap
for _, selector in ipairs({ "w[tv1]s[false]", "f[1]s[false]" }) do
    hl.workspace_rule({ workspace = selector, gaps_out = d.singleWindowGapsOut })
end
