# NEJEN

NEJEN is a minimal Hyprland desktop environment for Arch Linux, designed as a fast, daily-driver setup with a clean separation between system defaults and user overrides.

![The NEJEN desktop: Waybar top and bottom, fastfetch and btop in Alacritty, `nejen doctor` below right](docs/images/desktop.png)

## Key Features

* **Curated Hyprland Stack**: Waybar, Walker, Mako, SwayOSD, and Hypridle/Hyprlock configured out of the box with zero bloat.
* **Unified CLI**: System actions, themes, and toggles are managed through a single `nejen` binary (e.g., `nejen theme set`, `nejen doctor`).
* **Safe Overrides**: System defaults stay in the install directory. Every app gets a dedicated override file in `~/.config` that loads last and is never touched by an update.
* **TOML Themes & Keymaps**: Define themes and shortcuts in simple TOML files. `nejen` automatically renders them into native application configs and generates a dynamic cheat sheet.

## The Hub

Actions without dedicated shortcuts live in a central menu accessed with `Super+N`. Items are ordered to match the CLI command they trigger.

![The hub at its root: Theme, Capture, Toggles, Displays, Connect, Keys, Update, Doctor, About, Session](docs/images/hub.png)

Each branch opens one level at a time, and the prompt carries a breadcrumb of where you are. `Escape` steps back up a level rather than closing the menu, so a wrong turn costs nothing. All entries are defined in `config/hub.toml`, keeping menu configuration declarative and decoupled from the binary.

![Theme > Wallpaper, with the breadcrumb NEJEN > THEME > WALLPAPER](docs/images/hub-wallpaper.png)

Wallpapers can be changed directly from the hub menu or via keyboard shortcuts:

![Cycling wallpapers from the hub](docs/images/demo.gif)

## Installation

There are two ways in: the ISO, which turns a whole computer over to NEJEN, and `install.sh`, which adds it to an Arch Linux you already have.

### From the ISO

The ISO starts the NEJEN desktop straight from a USB stick, so you can check your screen, sound, and Wi-Fi before anything is written to the computer. The installer is on it, and needs no network.

You need a 64-bit PC, a USB stick of at least 4 GB, and a disk of at least 16 GB that may be **erased completely**. There is no dual-boot option; to keep another system, install Arch next to it yourself and use `install.sh`.

1. **Download the ISO** from [negensystems.com/iso](https://negensystems.com/iso), and check it against the `.sha256` file that comes with it: `sha256sum -c nejen-*.iso.sha256` on Linux, `certutil -hashfile <file> SHA256` on Windows. A damaged ISO can fail anywhere between the boot menu and the end of the installation.
2. **Write the ISO to the stick** as an image. Copying the file onto a formatted stick does not make it bootable. On Windows, use balenaEtcher, or Rufus in *DD Image mode*. On Linux, find the stick with `lsblk`, then:

   ```sh
   sudo dd if=nejen-*-x86_64.iso of=/dev/sdX bs=4M oflag=direct conv=fsync status=progress
   ```

3. **Turn Secure Boot off** in the computer's firmware setup. The boot loader is not signed, so with Secure Boot on the computer refuses the stick.
4. **Start from the stick** through the boot menu (often `F12`, `F10`, `F8`, or `Esc` right after power on). If the screen stays black after the NEJEN menu, restart and pick the *text installer* entry.
5. **Answer the installer**, which opens by itself: keyboard, disk, encryption, user, computer name, time zone. Nothing is written until you type `erase` at the very end.
6. **Restart** when it asks, take the stick out as soon as the screen goes dark, and log in.

If the installer stops with an error, its log is in `/var/log/nejen-disk.log`; please attach it when you report the problem.

### On an existing Arch Linux

You need Arch, or a derivative that uses `pacman`, installed on the disk (the Arch install medium itself will not do), a network connection, and a normal user who may use `sudo`. Do not run the installer as root: parts of the desktop come from the AUR, which cannot be used as root.

```sh
sudo pacman -Syu --needed git go base-devel
git clone https://github.com/negensystems/nejen.git ~/.local/share/nejen
cd ~/.local/share/nejen
./install.sh
```

This sets up a whole desktop, so it is not a light touch. The installer will:

* upgrade the system and install every package in `packages/core.txt`, through `pacman`, GitHub (for [Reloj](https://github.com/negensystems/reloj), the clock), and an AUR helper (`paru`, which it installs if you have neither it nor `yay`);
* compile `bin/nejen` and link it into `~/.local/bin`, with bash completion;
* write generated configs for Hyprland, Waybar, Alacritty, SwayOSD, Mako, btop, bluetuith, and Reloj into `~/.config`, and symlink the `fastfetch`, `walker`, `nvim`, and `uwsm` config directories;
* append a `source` line to `~/.bashrc`, and create `~/.XCompose` if you do not already have one;
* enable Bluetooth, a systemd user timer for battery monitoring on laptops, and, if the computer has no graphical login yet, a login screen (`greetd`).

Any file it would overwrite that NEJEN did not generate is moved aside to `<file>.pre-nejen.bak` first, so an existing setup stays recoverable. Pass `--no-packages` to skip the package step on a machine that already has them.

The AUR packages come last. If one of them fails to build, the desktop is set up regardless, and the installer ends by naming what is missing; `nejen install deps` tries again. The very last one, the screen-share picker, is compiled from source, which can take half an hour on a machine with 4 GB of RAM. You can stop it there and run `nejen install deps` another time.

Restart when it is done and log in. If you already had a login screen, such as GDM or SDDM, pick **Hyprland (uwsm-managed)** as the session.

NEJEN leaves the rest of an existing system alone. `nejen install system` applies the machine-wide defaults that the ISO comes with: a `ufw` firewall that drops incoming connections (SSH too: run `sudo ufw allow ssh` first if you need it), clock synchronization, `systemd-resolved`, and the boot splash (which stays hidden until `splash` is on your kernel command line).

### Checking the result

```sh
nejen doctor
```

This names anything that is missing or misconfigured, with the command that fixes it.

### Building the ISO

`archiso/build.sh` builds the ISO from your checkout into `archiso/out`. It ships exactly `packages/core.txt` plus `archiso/packages.live`, so a package added to the manifest reaches both kinds of install. The header of the script lists what it needs.

## Commands

All desktop operations route through the `nejen` binary. Inspect active shortcuts anytime with `nejen keys` (or `Super+/`), and run `nejen help` for the command summary.

The cheat sheet is generated directly from `keymap.toml` to stay in sync with your config:

## Usage

NEJEN is managed through a single command, `nejen`. Subcommands provide access to settings, actions, and system states.

### Core Shortcuts

These are the essential bindings for navigating the desktop and managing windows:

| Action | Key |
| --- | --- |
| **Open Terminal** | `Super+Enter` (`Super+Return`) |
| **Open Terminal (tmux)** | `Super+Alt+Enter` |
| **Move Focus** | `Super + H/J/K/L` (Vim directional) |
| **Move Window** | `Super + Shift + H/J/K/L` |
| **Toggle Floating** | `Super+T` |
| **Drag Floating Window** | `Super + Left Click` (hold and drag) |
| **Resize Floating Window** | `Super + Right Click` (hold and drag) |
| **Switch Workspace** | `Super + 1-0` |
| **Move to Workspace** | `Super + Shift + 1-0` |
| **Close Window** | `Super+Q` |
| **Timer and Stopwatch** | `Super+Ctrl+T` |

### General

| Command | Description |
| --- | --- |
| `nejen doctor` | Check system health and dependencies |
| `nejen update` | Pull repository updates and upgrade packages |
| `nejen search <query>` | Search official and AUR packages |
| `nejen version` | Show the installed NEJEN version |
| `nejen keys` | Open the searchable keybinding sheet |
| `nejen hub` | Open the main action menu (`Super+N`) |
| `nejen hub session` | Open power and session menu (`Super+Shift+N`) |
| `nejen lock` | Lock the screen (`Ctrl+Escape`) |
| `nejen install deps` | Install the NEJEN packages that are missing |
| `nejen install system` | Set up the firewall, clock, DNS, and boot splash |

### Theming & Display

| Command | Description |
| --- | --- |
| `nejen theme list` | List installed themes |
| `nejen theme set <name>` | Switch theme and reload app configs |
| `nejen theme current` | Show the active theme name |
| `nejen theme bg pick` | Open wallpaper selector (`Super+Shift+W`) |
| `nejen night toggle` | Toggle night light warmth filter (`Super+W`) |
| `nejen bar toggle` | Toggle Waybar visibility (`Super+B`) |
| `nejen bar restart` | Restart Waybar |

### Window Management

| Command | Description |
| --- | --- |
| `nejen win detach` | Float and pin active window (`Super+U`) |
| `nejen win gaps` | Toggle window gaps (`Super+G`) |
| `nejen win layout` | Toggle dwindle and master layouts (`Super+Y`) |
| `nejen win square` | Toggle 1:1 aspect ratio on single windows (`Super+O`) |
| `nejen win close-all` | Close all windows on current workspace |

### Hardware & Utilities

| Command | Description |
| --- | --- |
| `nejen screenshot` | Screenshot selected region (`Print`) |
| `nejen screenrecord` | Start or stop screen recording (`Super+R`) |
| `nejen keyboard clean` | Lock keyboard input for cleaning (`Super+Alt+K`) |
| `nejen dnd toggle` | Toggle notification Do Not Disturb (`Super+Ctrl+D`) |
| `nejen idle toggle` | Toggle sleep inhibitor / caffeine (`Super+I`) |
| `nejen audio switch` | Cycle active audio output device |
| `nejen keymap render` | Re-render Hyprland keybindings from `keymap.toml` |

## Customization

Place your overrides in the corresponding files. These load last and take priority over the shipped defaults, and no update touches them:

* **Keybindings**: `~/.config/nejen/keymap.toml`
* **Hub Actions**: `~/.config/nejen/hub.toml`
* **Hyprland Settings**: `~/.config/hypr/overrides.lua`
* **Waybar Styling**: `~/.config/waybar/overrides.css`
* **Reloj Styling**: `~/.config/reloj/overrides.css`
* **Alacritty Configuration**: `~/.config/alacritty/overrides.toml`
* **Custom Themes**: `~/.config/nejen/themes/<name>/theme.toml`
* **Wallpapers**: `~/.config/nejen/backgrounds/`

The files these sit alongside (`~/.config/hypr/hyprland.lua`, `~/.config/waybar/style.css`, and the rest) are generated, carry a `DO NOT EDIT` header, and *are* rewritten on every install and update. Edit the override file, not the generated one.

### Creating Custom Color Themes

NEJEN uses a universal color palette. When you change a theme color, it automatically applies to Waybar, Alacritty, Hyprlock, Neovim, and everything else in the system.

To create your own color theme:
1. Open the hub (`Super+N`) and select **Theme > Clone current theme**.
2. (Or run `nejen theme clone my-theme` in the terminal).
3. The system will create a copy of the current theme and open `~/.config/nejen/themes/<your-theme>/theme.toml` in your editor.
4. Edit the HEX color codes under the `[palette]` block to your liking.
5. Save the file and run `nejen theme set <your-theme>` to instantly apply your new colors across the entire system!

## Wallpapers

Images placed in `~/.config/nejen/backgrounds/` are automatically available in the wallpaper picker and rotation cycle. This directory is theme-independent, so changing themes will not overwrite custom wallpapers.

If your collection lives somewhere else, symlink it into place. Do this before anything creates the directory. `ln -s` pointed at an existing directory nests the link *inside* it rather than replacing it:

```bash
ln -s ~/Pictures/wallpapers ~/.config/nejen/backgrounds
```

![The wallpaper picker: names on the left, a live preview on the right](docs/images/wallpaper-picker.png)

| Action | Key | Command |
| --- | --- | --- |
| Browse with previews | `Super+Shift+W` | `nejen theme bg pick` |
| Next wallpaper | `Super+Ctrl+W` | `nejen theme bg next` |
| Previous wallpaper | `Super+Ctrl+Shift+W` | `nejen theme bg prev` |
| Random wallpaper | | `nejen theme bg random` |
| Set a specific wallpaper | | `nejen theme bg set <name\|path>` |
| Add images to collection | | `nejen theme bg add <file>...` |
| List available wallpapers | | `nejen theme bg list [--names]` |
| Show current wallpaper | | `nejen theme bg current [--name]` |
| Print wallpaper directory | | `nejen theme bg dir` |

These actions are also available under **Theme > Wallpaper** in the hub (`Super+N`).

`nejen theme bg set` accepts an absolute path, a filename, or a display name (e.g., `nejen theme bg set "Misty Ridge"` and `nejen theme bg set ~/Pictures/ridge.jpg`). Wallpapers resolve across three layers, first match winning: `~/.config/nejen/backgrounds/`, then the active theme's `backgrounds/` directory under `~/.config/nejen/themes/<name>/`, then the shipped theme's own. A file in an earlier layer shadows a same-named file in a later one. Use `--link` with `nejen theme bg add` to symlink files instead of copying them.

## Cleaning Mode

`nejen keyboard clean` disables keyboard input temporarily so you can safely wipe your keyboard. A Hyprland submap captures all keystrokes during the session, preventing accidental input, shortcut triggers, or dialog responses. A fullscreen countdown overlay displays remaining time and blocks accidental clicks.

| Action | Key | Command |
| --- | --- | --- |
| Clean for 30 seconds | `Super+Alt+K` | `nejen keyboard clean` |
| Custom duration | | `nejen keyboard clean --for 2m` |
| Finish early | middle click | `nejen keyboard clean --stop` |

This mode is also available under **Toggles > Cleaning mode** in the hub (`Super+N`). While active, Waybar shows a keyboard indicator that can be clicked to exit immediately.

Durations accept formats like `45`, `45s`, or `1m30s` (clamped between 5 seconds and 5 minutes). You can exit cleaning mode at any time via timeout, `nejen keyboard clean --stop`, middle clicking the overlay, or clicking the Waybar indicator.

## Boot and Lock

Boot splash, lock screen, and system info share a consistent design using the ASCII block mark from `logo.txt`.

![The NEJEN boot splash: the block wordmark above a progress line](docs/images/boot.png)

On encrypted installations, the Plymouth boot screen prompts for the disk passphrase directly within the splash theme:

![The boot splash asking for the disk passphrase](docs/images/boot-passphrase.png)

`nejen lock` (`Ctrl+Escape`) launches `hyprlock`, themed automatically using your active TOML settings with a blurred background, clock, user info, and passphrase input.

![The NEJEN lock screen: clock, date, user, passphrase field and the NEJEN mark](docs/images/lock.png)

## Built-in Bar Modules

Weather and countdown modules are built directly into the `nejen` binary, so the status bar needs no external script or interpreter:

* **Weather** (`nejen weather`): Location-aware weather via Open-Meteo (no API key required). Set static coordinates in `~/.config/nejen/weather.toml` (useful when on a VPN), or let it auto-detect via IP.
* **Countdown** (`nejen countdown`): Target date counter manageable from Waybar via `nejen countdown menu`. Events are stored in `~/.config/nejen/countdown.json`.

## Timer and Stopwatch

The bar's timer is [Reloj](https://github.com/negensystems/reloj), a small app of its own. Click it, press `Super+Ctrl+T`, or pick **Timer** in the hub to open its panel: presets, typed durations such as `1h30m`, and a stopwatch. On the bar, middle click starts or pauses the timer, right click resets it, and scrolling adds or removes a minute.

The clock itself stays hidden until it is needed. To keep it on screen, press the pin in its panel or choose **Toggles > Pinned clock**. It follows the active theme, and `nejen update` keeps it up to date.

## Project Structure

* `cmd/nejen/`: Go source code for the CLI dispatcher and helper commands.
* `config/`: Default configurations (Hyprland, Waybar, Walker, Alacritty, Neovim, etc.).
* `themes/` & `templates/`: Theme definitions and config templates.
* `packages/`: Package list (`core.txt` for base setup).
* `archiso/`: The live and install medium, built by `archiso/build.sh`.
* `packaging/`: PKGBUILD for building NEJEN as a pacman-owned package. The git-clone install above is the supported path; see the comments in the file for the rest.

## Why Go?

NEJEN is a single compiled Go binary rather than a tree of shell and Python scripts: no interpreter startup on the paths that run constantly, and a tooling layer a system upgrade cannot break. See [docs/why-go.md](docs/why-go.md) for details.

## Uninstall

There is no automated uninstaller. To back NEJEN out:

```sh
rm -f ~/.local/bin/nejen ~/.local/share/bash-completion/completions/nejen
rm -rf ~/.local/share/nejen ~/.local/state/nejen ~/.config/nejen
```

Then remove the NEJEN `source` line from `~/.bashrc`, delete the now-dangling symlinks under `~/.config` (`fastfetch`, `walker`, `nvim`, `uwsm`, and the generated app configs), and restore anything you want back from its `*.pre-nejen.bak` copy. Packages from `packages/core.txt` are left installed; remove the ones you do not want with `pacman -Rns`.

## License

This project is licensed under the MIT License. See [LICENSE](LICENSE) for details.
