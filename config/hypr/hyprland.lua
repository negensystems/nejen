-- NEJEN's Hyprland config, loaded by ~/.config/hypr/hyprland.lua. Later files win:
-- core, keymap, theme, this machine's setup, then the user's overrides.lua.

local home = os.getenv("HOME") or ""
local stateHome = os.getenv("XDG_STATE_HOME")
if not stateHome or stateHome == "" then
    stateHome = home .. "/.local/state"
end

local function resolveHyprDir()
    local src = debug and debug.getinfo(1, "S").source or ""
    if src:sub(1, 1) == "@" then
        local dir = src:sub(2):match("^(.*)/[^/]+$")
        if dir and dir ~= "" then
            return dir
        end
    end
    local nejenPath = os.getenv("NEJEN_PATH")
    if not nejenPath or nejenPath == "" then
        nejenPath = home .. "/.local/share/nejen"
    end
    return nejenPath .. "/config/hypr"
end

local function loadOptional(path)
    local f = io.open(path, "r")
    if not f then
        return
    end
    f:close()
    dofile(path)
end

local hyprDir = resolveHyprDir()

-- Without uwsm these are not set, and every key that runs `nejen` does nothing.
if (os.getenv("NEJEN_PATH") or "") == "" then
    local nejenPath = hyprDir:gsub("/config/hypr$", "")
    hl.env("NEJEN_PATH", nejenPath)
    hl.env("PATH", nejenPath .. "/bin:" .. (os.getenv("PATH") or "/usr/bin"))
end

dofile(hyprDir .. "/core/session.lua")
dofile(hyprDir .. "/core/surface.lua")
dofile(hyprDir .. "/core/devices.lua")
dofile(hyprDir .. "/core/cleaning.lua")
dofile(hyprDir .. "/core/rules.lua")

-- Rendered by `nejen keymap render`. Rebind in ~/.config/nejen/keymap.toml.
loadOptional(stateHome .. "/nejen/keymap/hyprland.lua")

-- Rendered by `nejen theme set`.
loadOptional(stateHome .. "/nejen/theme/hyprland.lua")

dofile(hyprDir .. "/monitors.lua")
dofile(hyprDir .. "/input.lua")
dofile(hyprDir .. "/envs.lua")
dofile(hyprDir .. "/theme.lua")
dofile(hyprDir .. "/autostart.lua")
dofile(hyprDir .. "/local.lua")
