-- Window and workspace helpers the binds and window events share.
local M = {}

-- Workspaces come in groups of ten. For slot i, "workspace" means slot i of the current group;
-- "group" means the same slot in group i.
function M.workspace(action, range, i)
    return function()
        local ws = hl.get_active_workspace()
        if not ws then
            return
        end
        local target
        if range == "group" then
            target = (i - 1) * 10 + (ws.id - 1) % 10 + 1
        else
            target = math.floor((ws.id - 1) / 10) * 10 + i
        end
        if action == "move" then
            hl.dispatch(hl.dsp.window.move({ workspace = target }))
        else
            hl.dispatch(hl.dsp.focus({ workspace = target }))
        end
    end
end

-- A size as a share of the focused monitor, in percent; 0 or nil keeps that side full size.
function M.screen_share(x, y)
    local mon = hl.get_active_monitor()
    if not mon or type(mon.width) ~= "number" or type(mon.height) ~= "number" or (x == 0 and y == 0) then
        return nil
    end
    return {
        x = (x and x > 0) and math.floor(mon.width * x / 100) or mon.width,
        y = (y and y > 0) and math.floor(mon.height * y / 100) or mon.height,
        relative = false,
    }
end

-- Grow (or with negative numbers shrink) the focused window by a percentage of its own size.
-- Returned as a function so the size is read when the key is pressed, not when the config loads.
function M.grow(x, y)
    return function()
        local w = hl.get_active_window()
        if w and w.size then
            hl.dispatch(hl.dsp.window.resize({ x = w.size.x * x / 100, y = w.size.y * y / 100, relative = true }))
        else
            hl.dispatch(hl.dsp.no_op())
        end
    end
end

-- The steps that shrink a window to a quarter of the screen height and park it in the
-- bottom-right corner: picture in picture.
function M.corner(w)
    local mon = hl.get_active_monitor()
    if not (mon and mon.width and mon.height and w and w.size) then
        return nil
    end
    local mon_w, mon_h = mon.width / mon.scale, mon.height / mon.scale
    local scale = (mon_h / 4) / w.size.y
    local width = math.floor(math.max(200, w.size.x * scale))
    local height = math.floor(math.max(150, w.size.y * scale))
    local margin = math.min(mon_w, mon_h) * 0.03
    return {
        hl.dsp.window.resize({ x = width, y = height, window = w }),
        hl.dsp.window.move({
            x = math.floor(mon.x + mon_w - width - margin),
            y = math.floor(mon.y + mon_h - height - margin),
            relative = false,
            window = w,
        }),
    }
end

-- When a window's title (or another field) matches, run `steps` on it, then size it to a share
-- of the screen and keep its aspect ratio. `plain` matches the text literally, not as a Lua pattern.
function M.fit(w, pattern, x, y, steps, plain, field)
    local value = w and w[field or "title"]
    if not (value and string.find(value, pattern, 1, plain)) then
        return
    end
    for _, step in ipairs(type(steps) == "table" and steps or { steps }) do
        hl.dispatch(step)
    end
    -- every step names the window: without it they act on whichever window has focus
    local size = M.screen_share(x, y)
    if size then
        size.window = w
        hl.dispatch(hl.dsp.window.resize(size))
    end
    hl.dispatch(hl.dsp.window.set_prop({ prop = "keep_aspect_ratio", value = "true", window = w }))
end

return M
