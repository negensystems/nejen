-- Hardware-specific settings, all off by default. Copy what a machine needs into
-- ~/.config/hypr/overrides.lua.

-- NVIDIA offload should be opt-in per app rather than forced globally on an
-- AMD-iGPU display, otherwise Wayland/GLX/VA-API apps crash or wake the dGPU.
-- hl.env("NVD_BACKEND", "direct")
-- hl.env("LIBVA_DRIVER_NAME", "nvidia")
-- hl.env("__GLX_VENDOR_LIBRARY_NAME", "nvidia")
