-- The scale of a built-in display, so that text has about the same size on every
-- laptop. Hyprland's "auto" makes a 15 inch 1080p one far too big.

local PER_INCH = 125

-- Resolution in pixels and size in mm, from the display's own EDID.
local function panel(path)
    local f = io.open(path .. "/edid", "rb")
    local edid = f and f:read("*a") or ""
    if f then
        f:close()
    end
    if #edid < 128 then
        return
    end
    local function at(low, high, upper)
        local h = edid:byte(high + 1)
        return edid:byte(low + 1) + (upper and math.floor(h / 16) or h % 16) * 256
    end
    local w, h = at(56, 58, true), at(59, 61, true)
    local mmW, mmH = at(66, 68, true), at(67, 68, false)
    if w > 0 and h > 0 and mmW > 0 and mmH > 0 then
        return w, h, mmW, mmH
    end
end

-- Hyprland takes steps of 1/120 that leave whole pixels. Below 1.2 is only blur.
local function nearest(w, h, ideal)
    local best = 1
    for n = 144, 240 do
        local s = n / 120
        if w * 120 % n == 0 and h * 120 % n == 0 and math.abs(s - ideal) < math.abs(best - ideal) then
            best = s
        end
    end
    return best
end

local scales = {}
for card = 0, 9 do
    for _, output in ipairs({ "eDP-1", "eDP-2", "LVDS-1", "DSI-1" }) do
        local w, h, mmW, mmH = panel("/sys/class/drm/card" .. card .. "-" .. output)
        if w then
            local ppi = math.sqrt(w * w + h * h) / math.sqrt(mmW * mmW + mmH * mmH) * 25.4
            scales[output] = nearest(w, h, ppi / PER_INCH)
        end
    end
end

-- The size a virtual machine reports is made up.
scales["Virtual-1"] = 1

return scales
