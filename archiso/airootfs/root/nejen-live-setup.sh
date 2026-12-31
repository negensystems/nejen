#!/bin/bash
# Runs once, inside the image while it is being built, after every package is in.
# pacman carries on when a hook fails, so build.sh checks for /etc/nejen-live,
# which is written last.
set -euo pipefail

# --- Shared with the installed system -----------------------------------------
# Each new user starts with a clone of NEJEN in place.
install -d /etc/skel/.local/share
tar -C /etc/skel/.local/share -xf /root/nejen.tar
NEJEN_PATH=/etc/skel/.local/share/nejen bash /etc/skel/.local/share/nejen/install/first-run/pacman-hooks.sh

sed -i 's/^#\(en_US.UTF-8 UTF-8\)/\1/' /etc/locale.gen
locale-gen
echo LANG=en_US.UTF-8 >/etc/locale.conf
echo KEYMAP=us >/etc/vconsole.conf
echo nejen >/etc/hostname
ln -sf /usr/share/zoneinfo/UTC /etc/localtime

# What install/first-run/dns-resolver.sh does, which cannot run in a chroot.
ln -sf /run/systemd/resolve/stub-resolv.conf /etc/resolv.conf
install -d /etc/systemd/resolved.conf.d
printf '[Resolve]\nLLMNR=no\n' >/etc/systemd/resolved.conf.d/10-nejen-no-llmnr.conf

# mkarchiso builds with one fixed date, so fontconfig does not notice new fonts.
fc-cache -sf

printf '[zram0]\nzram-size = min(ram / 2, 8192)\ncompression-algorithm = zstd\n' >/etc/systemd/zram-generator.conf
systemctl enable NetworkManager.service bluetooth.service fstrim.timer \
  systemd-resolved.service systemd-timesyncd.service

# --- The live user --------------------------------------------------------------
useradd -m -G wheel -s /bin/bash nejen
passwd -d nejen
runuser -u nejen -- env -i HOME=/home/nejen USER=nejen PATH=/usr/bin LANG=C.UTF-8 \
  NEJEN_SOURCE_PATH=/home/nejen/.local/share/nejen \
  /home/nejen/.local/share/nejen/bin/nejen install --user-only

cat >>/home/nejen/.config/hypr/overrides.lua <<'EOF_LUA'

-- The live medium opens the installer by itself.
hl.on("hyprland.start", function()
    hl.exec_cmd("uwsm-app -- xdg-terminal-exec --app-id=org.nejen.install nejen-live-install")
end)
EOF_LUA

# Nobody has a password to unlock the live session with.
rm -f /home/nejen/.config/hypr/hypridle.conf
echo '# No screensaver and no lock on the live medium.' >/home/nejen/.config/hypr/hypridle.conf
chown -h nejen: /home/nejen/.config/hypr/hypridle.conf

rm -f /root/nejen.tar /root/nejen-live-setup.sh /etc/pacman.d/hooks/zzz-nejen-live-setup.hook
touch /etc/nejen-live
