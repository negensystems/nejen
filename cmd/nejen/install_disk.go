package main

// nejen install disk: erases a disk and copies the live medium onto it, so it
// needs no network.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/BurntSushi/toml"
)

func init() {
	registerCommand("install disk", runInstallDisk)
}

const (
	liveImage  = "/run/archiso/airootfs" // the medium as built, without this session's changes
	liveExtras = "/usr/share/nejen-live" // what stays behind; written by archiso/build.sh
	diskTarget = "/mnt"
	diskLog    = "/var/log/nejen-disk.log" // copied onto the new system
	diskMin    = 16 << 30
)

// diskPlan holds every answer. --answers reads one from a TOML file.
type diskPlan struct {
	Disk       string `toml:"disk"`
	Encrypt    bool   `toml:"encrypt"`
	Passphrase string `toml:"passphrase"`
	User       string `toml:"user"`
	Password   string `toml:"password"`
	Hostname   string `toml:"hostname"`
	Timezone   string `toml:"timezone"`
	Keyboard   string `toml:"keyboard"`
}

// Only layouts that can type a password without a second, Latin one.
var diskKeyboards = []struct{ name, xkb, console string }{
	{"English (US)", "us", "us"},
	{"English (UK)", "gb", "uk"},
	{"Belgian", "be", "be-latin1"},
	{"Croatian / Slovene", "hr", "croat"},
	{"Czech", "cz", "cz-qwertz"},
	{"Danish", "dk", "dk-latin1"},
	{"Estonian", "ee", "et"},
	{"Finnish", "fi", "fi"},
	{"French", "fr", "fr-latin9"},
	{"French (Canada)", "ca", "cf"},
	{"German", "de", "de-latin1"},
	{"Hungarian", "hu", "hu"},
	{"Icelandic", "is", "is-latin1"},
	{"Italian", "it", "it"},
	{"Japanese", "jp", "jp106"},
	{"Norwegian", "no", "no-latin1"},
	{"Polish", "pl", "pl2"},
	{"Portuguese (Brazil)", "br", "br-abnt2"},
	{"Portuguese (Portugal)", "pt", "pt-latin1"},
	{"Spanish (Latin America)", "latam", "la-latin1"},
	{"Spanish (Spain)", "es", "es"},
	{"Swedish", "se", "sv-latin1"},
	{"Swiss German", "ch", "sg"},
	{"Turkish", "tr", "trq"},
}

type blockDevice struct {
	Path        string        `json:"path"`
	Size        uint64        `json:"size"`
	Model       string        `json:"model"`
	Type        string        `json:"type"`
	ReadOnly    bool          `json:"ro"`
	FSType      string        `json:"fstype"`
	Label       string        `json:"label"`
	Mountpoints []string      `json:"mountpoints"`
	Children    []blockDevice `json:"children"`
}

func (d blockDevice) holdsLiveMedium() bool {
	for _, m := range d.Mountpoints {
		if strings.HasPrefix(m, "/run/archiso") {
			return true
		}
	}
	for _, c := range d.Children {
		if c.holdsLiveMedium() {
			return true
		}
	}
	return false
}

func (d blockDevice) describe() string {
	model := strings.TrimSpace(d.Model)
	if model == "" {
		model = "unnamed disk"
	}
	return fmt.Sprintf("%s  %.0f GB  %s", d.Path, float64(d.Size)/1e9, model)
}

func (d blockDevice) contents() string {
	var found []string
	for _, c := range append([]blockDevice{{FSType: d.FSType, Label: d.Label}}, d.Children...) {
		switch {
		case c.Label != "":
			found = append(found, fmt.Sprintf("%s (%s)", c.Label, c.FSType))
		case c.FSType != "":
			found = append(found, c.FSType)
		}
	}
	if len(found) == 0 {
		return "nothing that is recognised"
	}
	return strings.Join(found, ", ")
}

func parseDisks(lsblk []byte) ([]blockDevice, error) {
	var listing struct {
		Devices []blockDevice `json:"blockdevices"`
	}
	if err := json.Unmarshal(lsblk, &listing); err != nil {
		return nil, err
	}
	var disks []blockDevice
	for _, d := range listing.Devices {
		if d.Type == "disk" && !d.ReadOnly && d.Size >= diskMin &&
			!strings.HasPrefix(d.Path, "/dev/zram") && !d.holdsLiveMedium() {
			disks = append(disks, d)
		}
	}
	return disks, nil
}

// Without NAME lsblk does not nest partitions, and the stick NEJEN runs from
// looks like any other disk.
var lsblkArgs = []string{"-J", "-b", "-o", "NAME,PATH,SIZE,MODEL,TYPE,RO,FSTYPE,LABEL,MOUNTPOINTS"}

func listDisks() ([]blockDevice, error) {
	out, err := exec.Command("lsblk", lsblkArgs...).Output()
	if err != nil {
		return nil, err
	}
	return parseDisks(out)
}

// partition names partition n: /dev/sda1, but /dev/nvme0n1p1.
func partition(disk string, n int) string {
	if last := disk[len(disk)-1]; last >= '0' && last <= '9' {
		return fmt.Sprintf("%sp%d", disk, n)
	}
	return fmt.Sprintf("%s%d", disk, n)
}

var (
	userPattern = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,30}$`)
	hostPattern = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
)

func checkUser(name string) error {
	if !userPattern.MatchString(name) {
		return errors.New("use lowercase letters, digits, - and _, starting with a letter")
	}
	passwd, _ := os.ReadFile(filepath.Join(liveImage, "etc", "passwd"))
	for _, line := range strings.Split(string(passwd), "\n") {
		// The live user goes away, so its name is free.
		if taken, _, _ := strings.Cut(line, ":"); taken == name && name != "nejen" {
			return fmt.Errorf("%q is a system account; pick another name", name)
		}
	}
	return nil
}

func checkHostname(name string) error {
	if !hostPattern.MatchString(name) {
		return errors.New("use letters, digits and - only")
	}
	return nil
}

func checkSecret(secret string) error {
	if secret == "" {
		return errors.New("it cannot be empty")
	}
	if strings.ContainsAny(secret, "\n\r") {
		return errors.New("it cannot contain a line break")
	}
	return nil
}

func checkTimezone(zone string) error {
	info, err := os.Stat(filepath.Join("/usr/share/zoneinfo", filepath.Clean("/"+zone)))
	if zone == "" || err != nil || info.IsDir() {
		return fmt.Errorf("unknown time zone %q", zone)
	}
	return nil
}

func consoleKeymap(xkb string) (string, error) {
	for _, k := range diskKeyboards {
		if k.xkb == xkb {
			return k.console, nil
		}
	}
	return "", fmt.Errorf("unknown keyboard layout %q", xkb)
}

func (p diskPlan) check(disks []blockDevice) error {
	known := false
	for _, d := range disks {
		known = known || d.Path == p.Disk
	}
	if !known {
		return fmt.Errorf("disk: %q is not a disk NEJEN can be installed on", p.Disk)
	}
	if err := checkUser(p.User); err != nil {
		return fmt.Errorf("user: %w", err)
	}
	if err := checkSecret(p.Password); err != nil {
		return fmt.Errorf("password: %w", err)
	}
	if p.Encrypt {
		if err := checkSecret(p.Passphrase); err != nil {
			return fmt.Errorf("passphrase: %w", err)
		}
	}
	if err := checkHostname(p.Hostname); err != nil {
		return fmt.Errorf("hostname: %w", err)
	}
	if err := checkTimezone(p.Timezone); err != nil {
		return err
	}
	_, err := consoleKeymap(p.Keyboard)
	return err
}

// --- Questions ---------------------------------------------------------------

// gum runs one prompt. Leaving is safe: nothing is written before the last one.
func gum(args ...string) string {
	cmd := exec.Command("gum", args...)
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, &out, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Println("\nNothing was changed.")
		os.Exit(1)
	}
	return strings.TrimRight(out.String(), "\n")
}

func gumYes(question, yes, no string) bool {
	cmd := exec.Command("gum", "confirm", question, "--affirmative", yes, "--negative", no)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() != 1 {
		fmt.Println("\nNothing was changed.")
		os.Exit(1)
	}
	return err == nil
}

func gumBox(lines ...string) {
	runVisible("gum", append([]string{"style", "--border", "rounded", "--border-foreground", "4", "--padding", "0 2"}, lines...)...)
}

// NEJEN's accent is ANSI green (2) in templates/alacritty.toml.tmpl.
func themePrompts() {
	for _, part := range []string{
		"CHOOSE_CURSOR_FOREGROUND", "CHOOSE_HEADER_FOREGROUND",
		"CONFIRM_PROMPT_FOREGROUND", "CONFIRM_SELECTED_BACKGROUND",
		"FILTER_HEADER_FOREGROUND", "FILTER_INDICATOR_FOREGROUND", "FILTER_MATCH_FOREGROUND",
		"INPUT_CURSOR_FOREGROUND", "INPUT_HEADER_FOREGROUND",
	} {
		os.Setenv("GUM_"+part, "2")
	}
	os.Setenv("GUM_CONFIRM_SELECTED_FOREGROUND", "0")
}

func askUntil(check func(string) error, args ...string) string {
	for {
		answer := gum(append([]string{"input"}, args...)...)
		err := check(answer)
		if err == nil {
			return answer
		}
		installWarn("%s", strings.ToUpper(err.Error()[:1])+err.Error()[1:])
	}
}

func askSecret(what string) string {
	for {
		first := askUntil(checkSecret, "--password", "--header", what)
		if gum("input", "--password", "--header", what+", once more") == first {
			return first
		}
		installWarn("Those two were different.")
	}
}

// applyKeyboard runs before any password is typed, so the same keys work later.
func applyKeyboard(xkb, console string) {
	if hyprEval(fmt.Sprintf("hl.config({ input = { kb_layout = %s } })", luaQuote(xkb))) != nil {
		exec.Command("loadkeys", console).Run()
	}
}

func askDiskPlan(disks []blockDevice) diskPlan {
	var p diskPlan

	gumBox("[ NEJEN // INSTALL ]", "",
		"Puts NEJEN on one of this computer's disks. Everything on that disk",
		"is erased, but not before you confirm it at the very end.", "",
		"Just looking around first? Pick \"Not now\". Super + Space opens apps,",
		"Super + Enter a terminal, and \"Install NEJEN\" among the apps brings",
		"this back.")
	if !gumYes("Install NEJEN on this computer?", "Install", "Not now") {
		os.Exit(0)
	}

	var names []string
	for _, k := range diskKeyboards {
		names = append(names, k.name)
	}
	layout := gum(append([]string{"choose", "--height", "12", "--header", "Keyboard layout"}, names...)...)
	for _, k := range diskKeyboards {
		if k.name == layout {
			p.Keyboard = k.xkb
			applyKeyboard(k.xkb, k.console)
		}
	}

	var choices []string
	for _, d := range disks {
		choices = append(choices, d.describe())
	}
	chosen := gum(append([]string{"choose", "--header", "Which disk should NEJEN replace?"}, choices...)...)
	var disk blockDevice
	for _, d := range disks {
		if d.describe() == chosen {
			disk = d
		}
	}
	p.Disk = disk.Path

	p.Encrypt = gumYes("Encrypt the disk? It protects your files if the computer is lost,\nand asks for a passphrase at every start.", "Encrypt", "Don't encrypt")
	if p.Encrypt {
		p.Passphrase = askSecret("Passphrase for the disk (it cannot be recovered)")
	}

	p.User = askUntil(checkUser, "--header", "Your user name", "--placeholder", "for example: ana")
	p.Password = askSecret("Password for " + p.User)
	p.Hostname = askUntil(checkHostname, "--header", "Name of this computer", "--value", "nejen")

	zones, _ := exec.Command("timedatectl", "list-timezones").Output()
	filter := exec.Command("gum", "filter", "--height", "12", "--header", "Time zone", "--placeholder", "Type a city...")
	filter.Stdin, filter.Stderr = bytes.NewReader(zones), os.Stderr
	zone, err := filter.Output()
	if err != nil {
		fmt.Println("\nNothing was changed.")
		os.Exit(1)
	}
	p.Timezone = strings.TrimSpace(string(zone))

	encrypted := "no"
	if p.Encrypt {
		encrypted = "yes"
	}
	gumBox("[ READY TO INSTALL ]", "",
		"Disk        "+disk.describe(),
		"Erases      "+disk.contents(),
		"Encrypted   "+encrypted,
		"User        "+p.User,
		"Computer    "+p.Hostname,
		"Time zone   "+p.Timezone,
		"Keyboard    "+layout)
	if gum("input", "--header", "Type erase to erase "+p.Disk+" and install NEJEN", "--placeholder", "erase") != "erase" {
		fmt.Println("\nNothing was changed.")
		os.Exit(1)
	}
	return p
}

// --- Installation --------------------------------------------------------------

type diskInstall struct {
	diskPlan
	log      *os.File
	rootUUID string // of the file system
	luksUUID string // of the encrypted partition around it, or ""
}

func (d *diskInstall) pipe(stdin, name string, args ...string) error {
	fmt.Fprintf(d.log, "\n$ %s %s\n", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(stdin), d.log, d.log
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func (d *diskInstall) run(name string, args ...string) error {
	return d.pipe("", name, args...)
}

func (d *diskInstall) chroot(args ...string) error {
	return d.run("arch-chroot", append([]string{diskTarget}, args...)...)
}

func (d *diskInstall) uuid(device string) (string, error) {
	out, err := exec.Command("blkid", "-s", "UUID", "-o", "value", device).Output()
	id := strings.TrimSpace(string(out))
	if err != nil || id == "" {
		return "", fmt.Errorf("no UUID on %s", device)
	}
	return id, nil
}

func writeTarget(path, content string, mode os.FileMode) error {
	path = filepath.Join(diskTarget, path)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	// Written fresh, so that the mode applies and no symlink is followed.
	os.Remove(path)
	return os.WriteFile(path, []byte(content), mode)
}

func firstError(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (d *diskInstall) release() {
	d.run("umount", "-R", diskTarget)
	d.run("cryptsetup", "close", "nejen-root")
}

// vacate closes what is open on the disk: sfdisk refuses one that is in use.
func (d *diskInstall) vacate(dev blockDevice) {
	for _, child := range dev.Children {
		d.vacate(child)
	}
	for _, m := range dev.Mountpoints {
		switch m {
		case "":
		case "[SWAP]":
			d.run("swapoff", dev.Path)
		default:
			d.run("umount", m)
		}
	}
	if dev.Type == "crypt" {
		d.run("cryptsetup", "close", filepath.Base(dev.Path))
	}
}

// A BIOS boot partition next to the EFI one lets the disk start either way.
const partitionTable = `label: gpt
size=1MiB, type=21686148-6449-6E6F-744E-656564454649
size=1GiB, type=C12A7328-F81F-11D2-BA4B-00A0C93EC93B
type=4F68BCE3-E8CD-4DB1-96E7-FBCAF984B709
`

func (d *diskInstall) partitionDisk() error {
	return firstError(
		// udev may still be looking at the disk.
		func() error { return d.run("udevadm", "settle") },
		func() error {
			return d.pipe(partitionTable, "sfdisk", "--wipe", "always", "--wipe-partitions", "always", d.Disk)
		},
		func() error { return d.run("udevadm", "settle") },
	)
}

func (d *diskInstall) makeFileSystems() error {
	boot, root := partition(d.Disk, 2), partition(d.Disk, 3)
	if err := d.run("mkfs.fat", "-F", "32", "-n", "NEJENBOOT", boot); err != nil {
		return err
	}

	if d.Encrypt {
		err := firstError(
			func() error {
				return d.pipe(d.Passphrase, "cryptsetup", "luksFormat", "--batch-mode", "--type", "luks2", "--key-file", "-", root)
			},
			func() error {
				return d.pipe(d.Passphrase, "cryptsetup", "open", "--key-file", "-", root, "nejen-root")
			},
		)
		if err != nil {
			return err
		}
		if d.luksUUID, err = d.uuid(root); err != nil {
			return err
		}
		root = "/dev/mapper/nejen-root"
	}

	err := firstError(
		func() error { return d.run("mkfs.btrfs", "--force", "--label", "nejen", root) },
		func() error { return d.run("mount", "-t", "btrfs", root, diskTarget) },
		func() error {
			for _, sub := range []string{"@", "@home", "@log", "@pkg"} {
				if err := d.run("btrfs", "subvolume", "create", filepath.Join(diskTarget, sub)); err != nil {
					return err
				}
			}
			return nil
		},
		func() error { return d.run("umount", diskTarget) },
	)
	if err != nil {
		return err
	}
	if d.rootUUID, err = d.uuid(root); err != nil {
		return err
	}

	for _, m := range [][2]string{{"@", "/"}, {"@home", "/home"}, {"@log", "/var/log"}, {"@pkg", "/var/cache/pacman/pkg"}} {
		if err := d.run("mount", "--mkdir", "-t", "btrfs", "-o", "noatime,compress=zstd:1,subvol="+m[0], root, filepath.Join(diskTarget, m[1])); err != nil {
			return err
		}
	}
	return d.run("mount", "--mkdir", "-t", "vfat", "-o", "fmask=0077,dmask=0077", boot, filepath.Join(diskTarget, "boot"))
}

var rsyncPercent = regexp.MustCompile(`\s(\d+)%`)

func (d *diskInstall) copySystem() error {
	cmd := exec.Command("rsync", "-aHAX", "--numeric-ids", "--no-inc-recursive", "--info=progress2",
		"--exclude-from="+filepath.Join(liveExtras, "files"), "--exclude="+liveExtras,
		"--exclude=/etc/nejen-live", "--exclude=/home/*", liveImage+"/", diskTarget+"/")
	cmd.Stderr = d.log
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	lines := bufio.NewScanner(out)
	lines.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
			return i + 1, data[:i], nil
		}
		return 0, nil, nil
	})
	for lines.Scan() {
		if m := rsyncPercent.FindStringSubmatch(lines.Text()); m != nil {
			fmt.Printf("\r    %3s%%", m[1])
		}
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("rsync: %w", err)
	}
	fmt.Println("\r    100%")
	return nil
}

func diskHooks(encrypted bool) string {
	crypt := ""
	if encrypted {
		crypt = "sd-encrypt "
	}
	// keyboard before autodetect: any keyboard works at the passphrase prompt.
	return "HOOKS=(base systemd keyboard autodetect microcode modconf kms sd-vconsole block " + crypt + "filesystems fsck)\n"
}

func (d *diskInstall) configureSystem() error {
	fstab, err := exec.Command("genfstab", "-U", diskTarget).Output()
	if err != nil {
		return fmt.Errorf("genfstab: %w", err)
	}
	console, err := consoleKeymap(d.Keyboard)
	if err != nil {
		return err
	}
	livePackages, err := os.ReadFile(filepath.Join(liveExtras, "packages"))
	if err != nil {
		return err
	}

	zone := filepath.Join(diskTarget, "etc", "localtime")
	os.Remove(zone)
	os.Remove(filepath.Join(diskTarget, "etc", "machine-id"))
	return firstError(
		func() error { return writeTarget("/etc/fstab", string(fstab), 0644) },
		func() error { return writeTarget("/etc/hostname", d.Hostname+"\n", 0644) },
		func() error {
			return writeTarget("/etc/vconsole.conf", fmt.Sprintf("KEYMAP=%s\nXKBLAYOUT=%s\n", console, d.Keyboard), 0644)
		},
		func() error { return os.Symlink("/usr/share/zoneinfo/"+d.Timezone, zone) },
		func() error { return d.run("systemd-machine-id-setup", "--root="+diskTarget) },
		func() error { return writeTarget("/etc/mkinitcpio.conf.d/nejen-disk.conf", diskHooks(d.Encrypt), 0644) },
		func() error { return d.chroot("userdel", "nejen") },
		func() error {
			return d.chroot(append([]string{"pacman", "-Rns", "--noconfirm"}, strings.Fields(string(livePackages))...)...)
		},
		// Every mirror is commented out as packaged; these two are worldwide.
		func() error {
			return d.chroot("sed", "-E", "-i", `/(geo|fastly)\.mirror\.pkgbuild\.com/s/^#//`, "/etc/pacman.d/mirrorlist")
		},
		func() error { return d.chroot("pacman-key", "--init") },
		func() error { return d.chroot("pacman-key", "--populate") },
		func() error {
			// Networks joined on the live medium.
			return d.run("cp", "-a", "/etc/NetworkManager/system-connections", filepath.Join(diskTarget, "etc", "NetworkManager"))
		},
	)
}

func (d *diskInstall) userTree() string {
	return filepath.Join("/home", d.User, ".local", "share", "nejen")
}

func (d *diskInstall) createUser() error {
	home := filepath.Join("/home", d.User)
	return firstError(
		func() error {
			return writeTarget("/etc/sudoers.d/10-wheel", "%wheel ALL=(ALL:ALL) ALL\n", 0440)
		},
		func() error { return d.chroot("useradd", "-m", "-G", "wheel", "-s", "/bin/bash", d.User) },
		func() error { return d.pipe(d.User+":"+d.Password+"\n", "arch-chroot", diskTarget, "chpasswd") },
		func() error {
			return d.chroot("runuser", "-u", d.User, "--", "env", "-i", "HOME="+home, "USER="+d.User,
				"PATH=/usr/bin", "LANG=en_US.UTF-8", "NEJEN_SOURCE_PATH="+d.userTree(),
				filepath.Join(d.userTree(), "bin", "nejen"), "install", "--user-only")
		},
		func() error {
			if d.Keyboard == "us" {
				return nil
			}
			f, err := os.OpenFile(filepath.Join(diskTarget, home, ".config", "hypr", "overrides.lua"), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = fmt.Fprintf(f, "\n\n-- Keyboard layout picked during installation.\nhl.config({ input = { kb_layout = %s } })\n", luaQuote(d.Keyboard))
			return err
		},
	)
}

func limineConf(rootUUID, luksUUID string) string {
	root := "root=UUID=" + rootUUID
	if luksUUID != "" {
		// tries=0 keeps asking. By default the third typo ends in emergency mode.
		root = "rd.luks.name=" + luksUUID + "=root rd.luks.options=" + luksUUID + "=tries=0 root=/dev/mapper/root"
	}
	root += " rootflags=subvol=@ rw"
	entry := func(title, cmdline string) string {
		return fmt.Sprintf("\n/%s\n    protocol: linux\n    path: boot():/vmlinuz-linux\n    module_path: boot():/initramfs-linux.img\n    cmdline: %s\n", title, cmdline)
	}
	return "timeout: 3\ninterface_branding: NEJEN\n" +
		entry("NEJEN", root+" quiet splash") +
		entry("NEJEN, text mode (if the screen stays black)", root+" nomodeset systemd.unit=multi-user.target")
}

// The BIOS stage on the disk and limine-bios.sys must be the same version.
const limineHook = `[Trigger]
Operation = Upgrade
Type = Package
Target = limine

[Action]
Description = Updating the Limine boot loader...
When = PostTransaction
Exec = /usr/bin/bash -c 'install -m644 /usr/share/limine/BOOT{X64,IA32}.EFI /boot/EFI/BOOT/ && install -m644 /usr/share/limine/limine-bios.sys /boot/ && limine bios-install "/dev/$(lsblk -ndo PKNAME "$(findmnt -no SOURCE /boot)")" 1 && sync'
`

func (d *diskInstall) installBootLoader() error {
	kernels, _ := filepath.Glob(filepath.Join(diskTarget, "usr", "lib", "modules", "*", "vmlinuz"))
	if len(kernels) != 1 {
		return fmt.Errorf("expected one kernel on the new system, found %d", len(kernels))
	}
	boot := filepath.Join(diskTarget, "boot")
	efi := filepath.Join(boot, "EFI", "BOOT")
	err := firstError(
		// The image ships with an empty /boot.
		func() error { return d.run("install", "-m644", kernels[0], filepath.Join(boot, "vmlinuz-linux")) },
		func() error { return d.run("install", "-d", efi) },
		func() error {
			return d.run("install", "-m644", "/usr/share/limine/BOOTX64.EFI", "/usr/share/limine/BOOTIA32.EFI", efi)
		},
		func() error { return d.run("install", "-m644", "/usr/share/limine/limine-bios.sys", boot) },
		func() error { return d.run("limine", "bios-install", d.Disk, "1") },
		func() error { return writeTarget("/boot/limine.conf", limineConf(d.rootUUID, d.luksUUID), 0644) },
		func() error { return writeTarget("/etc/pacman.d/hooks/nejen-limine.hook", limineHook, 0644) },
	)
	if err != nil {
		return err
	}

	// Firmware also finds EFI/BOOT without an entry, so this may fail.
	if _, err := os.Stat("/sys/firmware/efi/efivars"); err == nil {
		d.run("efibootmgr", "--create", "--disk", d.Disk, "--part", "2", "--label", "NEJEN", "--loader", `\EFI\BOOT\BOOTX64.EFI`)
	}
	return nil
}

func (d *diskInstall) applySystemDefaults() error {
	// boot-theme.sh last: it builds the boot image.
	for _, script := range []string{"login-manager.sh", "firewall.sh", "boot-theme.sh"} {
		if err := d.chroot("env", "NEJEN_PATH="+d.userTree(), "bash", filepath.Join(d.userTree(), "install", "first-run", script)); err != nil {
			return fmt.Errorf("%s: %w", script, err)
		}
	}
	if _, err := os.Stat(filepath.Join(diskTarget, "boot", "initramfs-linux.img")); err != nil {
		return errors.New("no boot image was built")
	}
	return nil
}

func (d *diskInstall) finish() error {
	d.run("cp", diskLog, filepath.Join(diskTarget, diskLog))
	return firstError(
		func() error { return d.run("umount", "-R", diskTarget) },
		func() error {
			if d.Encrypt {
				return d.run("cryptsetup", "close", "nejen-root")
			}
			return nil
		},
		// umount does not write out the boot loader: it is outside the file systems.
		func() error { return d.run("sync", d.Disk) },
	)
}

func (d *diskInstall) install() error {
	d.release() // whatever an earlier attempt left mounted
	disks, _ := listDisks()
	for _, disk := range disks {
		if disk.Path == d.Disk {
			d.vacate(disk)
		}
	}
	steps := []struct {
		title string
		do    func() error
	}{
		{"Partitioning " + d.Disk, d.partitionDisk},
		{"Creating the file systems", d.makeFileSystems},
		{"Copying NEJEN to the disk", d.copySystem},
		{"Setting up the system", d.configureSystem},
		{"Creating your account", d.createUser},
		{"Installing the boot loader", d.installBootLoader},
		{"Building the boot image", d.applySystemDefaults},
		{"Finishing up", d.finish},
	}
	for _, step := range steps {
		installLog("%s", step.title)
		if err := step.do(); err != nil {
			return fmt.Errorf("%s failed: %w", strings.ToLower(step.title[:1])+step.title[1:], err)
		}
	}
	return nil
}

func dieDisk(format string, a ...interface{}) {
	fmt.Fprintf(os.Stderr, "nejen install disk: "+format+"\n", a...)
	os.Exit(1)
}

func runInstallDisk(args []string) {
	answers := ""
	if len(args) == 2 && args[0] == "--answers" {
		answers = args[1]
	} else if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "usage: nejen install disk [--answers <file.toml>]")
		os.Exit(2)
	}
	if _, err := os.Stat("/etc/nejen-live"); err != nil {
		dieDisk("this runs on the NEJEN live medium only.\nTo set NEJEN up on the Arch system you are using now, run install.sh.")
	}
	if os.Geteuid() != 0 {
		// The two variables let applyKeyboard reach the desktop session.
		argv := append([]string{"sudo", "--preserve-env=HYPRLAND_INSTANCE_SIGNATURE,XDG_RUNTIME_DIR", nejenSelf(), "install", "disk"}, args...)
		err := syscall.Exec("/usr/bin/sudo", argv, os.Environ())
		dieDisk("%v", err)
	}

	disks, err := listDisks()
	if err != nil {
		dieDisk("cannot list the disks: %v", err)
	}
	if len(disks) == 0 {
		dieDisk("no disk of at least 16 GB was found.\nIf this computer has one, look in its BIOS setup for a storage mode called RAID, RST\nor VMD, and switch it to AHCI.")
	}

	themePrompts()
	var plan diskPlan
	if answers == "" {
		plan = askDiskPlan(disks)
	} else if _, err := toml.DecodeFile(answers, &plan); err != nil {
		dieDisk("%v", err)
	}
	if err := plan.check(disks); err != nil {
		dieDisk("%v", err)
	}

	log, err := os.OpenFile(diskLog, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		dieDisk("%v", err)
	}
	d := &diskInstall{diskPlan: plan, log: log}
	if err := d.install(); err != nil {
		d.release()
		tail, _ := exec.Command("tail", "-n", "15", diskLog).Output()
		fmt.Fprintf(os.Stderr, "\n%s\n", tail)
		dieDisk("%v\nThe disk is not usable yet. The full log is in %s; running this again starts over.", err, diskLog)
	}

	installLog("NEJEN is installed.")
	if answers == "" && gumYes("Restart now? Take the USB stick out as soon as the screen goes dark.", "Restart", "Stay here") {
		runVisible("systemctl", "reboot")
	}
}
