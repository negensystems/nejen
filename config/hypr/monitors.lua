-- Every display runs its preferred mode, at the scale that suits it. Your own
-- choices go in ~/.config/hypr/overrides.lua, for example:
-- hl.monitor({ output = "DP-3", mode = "3840x2160@120", position = "0x0", scale = 1.5 })
-- `hyprctl monitors` lists the outputs and their modes.
hl.monitor({
    output = "",
    mode = "preferred",
    position = "auto",
    scale = "auto",
})

-- A built-in display gets its scale from core/scale.lua, unless overrides.lua
-- has a rule for it or for every display.
local builtin = dofile(debug.getinfo(1, "S").source:match("^@(.*)/") .. "/core/scale.lua")
local monitor = hl.monitor
for output, scale in pairs(builtin) do
    monitor({ output = output, mode = "preferred", position = "auto", scale = scale })
end
hl.monitor = function(spec)
    if (spec.output or "") ~= "" then
        builtin[spec.output] = nil
    end
    monitor(spec)
    if (spec.output or "") == "" then
        for output, scale in pairs(builtin) do
            local own = { scale = scale }
            for key, value in pairs(spec) do
                own[key] = value
            end
            own.output = output
            monitor(own)
        end
    end
end

-- X11 apps are not scaled (force_zero_scaling in core/session.lua). On a HiDPI
-- display, GTK ones follow this instead:
-- hl.env("GDK_SCALE", "2")
