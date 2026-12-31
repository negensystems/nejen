#!/bin/bash
# Build the NEJEN ISO from this checkout.
#
#   archiso/build.sh        the ISO, building those packages first if there are none
#   archiso/build.sh aur    only (re)build the AUR packages and Reloj, into archiso/local-repo
#
# Needs archiso, base-devel, git, go, jq and about 25 GB free in $NEJEN_ISO_WORK
# (default /var/tmp). Runs as a normal user; sudo is only used to install what
# the AUR packages need to build. The ISO ends up in archiso/out.

set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(dirname "$here")"
repo="$here/local-repo"
out="$here/out"
UPSTREAM=https://github.com/negensystems/nejen.git

die() { echo "build.sh: $*" >&2; exit 1; }
say() { printf '\033[32m==>\033[0m %s\n' "$*"; }

# Package names from one section of a manifest: "Official repos", "AUR", ...
section() {
  awk -v want="## $2" 'index($0, "## ") == 1 { on = index($0, want) == 1; next }
    on && !/^[[:space:]]*(#|$)/ { print $1 }' "$1"
}

# build_package NAME REPOSITORY DIR, where DIR holds the PKGBUILD. Needs $work.
build_package() {
  local deps missing dep wanted=()
  say "Building $1"
  git clone -q --depth 1 "$2" "$work/$1"
  cd "$work/$1/$3"

  mapfile -t deps < <(sed -nE 's/^\s*(make)?depends(_x86_64)? = //p' .SRCINFO | sort -u)
  missing="$(pacman -T "${deps[@]}" || true)"
  for dep in $missing; do
    # What only the AUR has (walker wants elephant) is a runtime need.
    if pacman -Sp "$dep" &>/dev/null; then wanted+=("$dep"); fi
  done
  ((${#wanted[@]} == 0)) || sudo pacman -S --needed --noconfirm --asdeps "${wanted[@]}"

  # shellcheck disable=SC2046
  gpg --recv-keys $(sed -nE 's/^\s*validpgpkeys = //p' .SRCINFO) 2>/dev/null || true
  PKGDEST="$repo" makepkg -d --noconfirm --needed || (($? == 13)) || die "$1 failed to build"
  cd "$here"
}

build_aur() {
  local work pkg base
  local -A seen=()
  mkdir -p "$repo"
  work="$(mktemp -d "${NEJEN_ISO_WORK:-/var/tmp}/nejen-aur.XXXXXX")"
  trap 'rm -rf "$work"' RETURN

  for pkg in $(section "$root/packages/core.txt" AUR) $(section "$here/packages.live" AUR); do
    # One recipe can build several of the packages (elephant and its providers).
    base="$(curl -fsS "https://aur.archlinux.org/rpc/v5/info?arg[]=$pkg" | jq -r '.results[0].PackageBase // empty')"
    [[ -n $base ]] || die "$pkg is not in the AUR"
    [[ -z ${seen[$base]:-} ]] || continue
    seen[$base]=1

    build_package "$base" "https://aur.archlinux.org/$base.git" .
  done
  for pkg in $(section "$root/packages/core.txt" "NEGEN SYSTEMS"); do
    build_package "$pkg" "https://github.com/negensystems/$pkg.git" packaging
  done

  rm -f "$repo"/nejen-aur.{db,files}*
  repo-add -q -p "$repo/nejen-aur.db.tar.gz" "$repo"/*.pkg.tar.zst
}

# The clone that new users start with. It follows origin/main for `nejen update`.
nejen_tree() {
  local tree="$1"
  git clone -q "$root" "$tree"
  git -C "$tree" remote set-url origin "$UPSTREAM"
  git -C "$tree" checkout -q -B main
  git -C "$tree" config branch.main.remote origin
  git -C "$tree" config branch.main.merge refs/heads/main

  if ! git -C "$root" merge-base --is-ancestor HEAD origin/main; then
    say "WARNING: this commit is not on origin/main, so 'nejen update' will fail on what this ISO installs."
  fi
  if [[ -n $(git -C "$root" status --porcelain) ]]; then
    say "WARNING: including uncommitted changes. Fine for testing, not for a release."
    git -C "$root" ls-files -z --cached --others --exclude-standard |
      rsync -a --from0 --files-from=- --ignore-missing-args "$root/" "$tree/"
    git -C "$root" ls-files -z --deleted | (cd "$tree" && xargs -0r rm -f --)
  fi
  go build -C "$tree" -o bin/nejen ./cmd/nejen
}

build_iso() {
  local work profile airootfs iso cmd
  command -v mkarchiso >/dev/null || die "archiso is not installed"
  compgen -G "$repo/nejen-aur.db*" >/dev/null || build_aur

  work="$(mktemp -d "${NEJEN_ISO_WORK:-/var/tmp}/nejen-iso.XXXXXX")"
  profile="$work/profile"
  airootfs="$work/build/x86_64/airootfs"
  mkdir -p "$profile" "$out" "$work/cache"

  cp -R "$here"/{airootfs,efiboot,grub,syslinux,profiledef.sh} "$profile/"
  sed "s|@REPO@|$repo|; s|@CACHE@|${NEJEN_ISO_CACHE:-$work/cache}|" "$here/pacman.conf" >"$profile/pacman.conf"
  {
    section "$root/packages/core.txt" "Official repos"
    section "$root/packages/core.txt" AUR
    section "$root/packages/core.txt" "NEGEN SYSTEMS"
    section "$here/packages.live" "Live medium only"
    section "$here/packages.live" "Kept on"
    section "$here/packages.live" AUR
  } >"$profile/packages.x86_64"

  nejen_tree "$work/nejen"
  # A tarball, because mkarchiso drops the modes of what is in airootfs.
  tar -C "$work" --owner=0 --group=0 -cf "$profile/airootfs/root/nejen.tar" nejen

  # What `nejen install disk` leaves behind on the medium.
  mkdir -p "$profile/airootfs/usr/share/nejen-live"
  (cd "$profile/airootfs" && find . -mindepth 1 -not -type d -printf '/%P\n') >"$work/files"
  mv "$work/files" "$profile/airootfs/usr/share/nejen-live/files"
  section "$here/packages.live" "Live medium only" >"$profile/airootfs/usr/share/nejen-live/packages"

  mkarchiso -v -w "$work/build" -o "$work/out" "$profile"

  [[ -e $airootfs/etc/nejen-live ]] ||
    die "the live system was not set up: look for 'Setting up the NEJEN live system' above"
  for cmd in Hyprland waybar alacritty xdg-terminal-exec walker elephant reloj uwsm greetd tuigreet zen-browser firefox hyprlock limine; do
    [[ -e $airootfs/usr/bin/$cmd ]] || die "$cmd is missing from the image"
  done

  grep -rqs CaskaydiaMono "$airootfs/var/cache/fontconfig" ||
    die "the image does not list its own fonts, so the bar would show empty boxes"

  iso="$(basename "$work"/out/*.iso)"
  mv "$work/out/$iso" "$out/$iso"
  (cd "$out" && sha256sum "$iso" >"$iso.sha256")
  # The build tree belongs to sub-UIDs that only a user namespace may delete.
  if ((EUID == 0)); then rm -rf "$work"; else unshare --map-auto --map-root-user rm -rf "$work"; fi
  say "Built $out/$iso ($(du -h "$out/$iso" | cut -f1))"
}

case "${1:-iso}" in
aur) build_aur ;;
iso) build_iso ;;
*) die "usage: archiso/build.sh [aur|iso]" ;;
esac
