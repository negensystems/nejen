#!/usr/bin/env bash
# shellcheck disable=SC2034

iso_name="nejen"
iso_label="NEJEN_$(date --date="@${SOURCE_DATE_EPOCH:-$(date +%s)}" +%Y%m)"
iso_publisher="NEGEN SYSTEMS <https://github.com/negensystems/nejen>"
iso_application="NEJEN live and install medium"
iso_version="$(date --date="@${SOURCE_DATE_EPOCH:-$(date +%s)}" +%Y.%m.%d)"
install_dir="nejen"
bootmodes=('bios.syslinux' 'uefi.systemd-boot')
pacman_conf="pacman.conf"
airootfs_image_type="squashfs"
# zstd is a little larger than xz but reads several times faster. Left alone,
# mksquashfs takes a quarter of the RAM.
airootfs_image_tool_options=('-comp' 'zstd' '-Xcompression-level' '19' '-b' '1M' '-mem-percent' '10')
file_permissions=(
  ["/etc/sudoers.d"]="0:0:750"
  ["/etc/sudoers.d/nejen-live"]="0:0:440"
  ["/root"]="0:0:750"
  ["/usr/local/bin/nejen-live-install"]="0:0:755"
  ["/usr/local/bin/nejen-live-session"]="0:0:755"
)
