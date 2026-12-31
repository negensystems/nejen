package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const lsblkSample = `{"blockdevices": [
  {"path":"/dev/loop0","size":3000000000,"model":null,"type":"loop","ro":true,"fstype":"squashfs","label":null,"mountpoints":["/run/archiso/airootfs"]},
  {"path":"/dev/sda","size":62000000000,"model":"USB Stick","type":"disk","ro":false,"fstype":"iso9660","label":"NEJEN_202612","mountpoints":[null],
    "children":[{"path":"/dev/sda1","size":3000000000,"model":null,"type":"part","ro":false,"fstype":"iso9660","label":"NEJEN_202612","mountpoints":["/run/archiso/bootmnt"]}]},
  {"path":"/dev/sdc","size":128000000000,"model":"Ventoy Stick","type":"disk","ro":false,"fstype":null,"label":null,"mountpoints":[null],
    "children":[{"path":"/dev/sdc1","size":127900000000,"model":null,"type":"part","ro":false,"fstype":"exfat","label":"Ventoy","mountpoints":[null],
      "children":[{"path":"/dev/mapper/ventoy","size":2697691136,"model":null,"type":"dm","ro":true,"fstype":"iso9660","label":"NEJEN_202612","mountpoints":["/run/archiso/bootmnt"]}]}]},
  {"path":"/dev/sdb","size":8000000000,"model":"Small","type":"disk","ro":false,"fstype":null,"label":null,"mountpoints":[null]},
  {"path":"/dev/zram0","size":32000000000,"model":null,"type":"disk","ro":false,"fstype":"swap","label":null,"mountpoints":["[SWAP]"]},
  {"path":"/dev/nvme0n1","size":1000204886016,"model":"Some SSD ","type":"disk","ro":false,"fstype":null,"label":null,"mountpoints":[null],
    "children":[{"path":"/dev/nvme0n1p1","size":104857600,"model":null,"type":"part","ro":false,"fstype":"vfat","label":"SYSTEM","mountpoints":[null]},
                {"path":"/dev/nvme0n1p2","size":900000000000,"model":null,"type":"part","ro":false,"fstype":"BitLocker","label":null,"mountpoints":[null]}]}
]}`

// The stick NEJEN is running from must never be offered for erasing.
func TestParseDisksOffersOnlyRealTargets(t *testing.T) {
	disks, err := parseDisks([]byte(lsblkSample))
	if err != nil {
		t.Fatal(err)
	}
	if len(disks) != 1 || disks[0].Path != "/dev/nvme0n1" {
		t.Fatalf("got %+v, want only /dev/nvme0n1", disks)
	}
	if got, want := disks[0].describe(), "/dev/nvme0n1  1000 GB  Some SSD"; got != want {
		t.Errorf("describe = %q, want %q", got, want)
	}
	if got, want := disks[0].contents(), "SYSTEM (vfat), BitLocker"; got != want {
		t.Errorf("contents = %q, want %q", got, want)
	}
}

// The sample above only helps if the real lsblk nests like it.
func TestLsblkNestsPartitionsUnderTheirDisk(t *testing.T) {
	out, err := exec.Command("lsblk", lsblkArgs...).Output()
	if err != nil {
		t.Skipf("no usable lsblk: %v", err)
	}
	var listing struct {
		Devices []blockDevice `json:"blockdevices"`
	}
	if err := json.Unmarshal(out, &listing); err != nil {
		t.Fatal(err)
	}
	for _, d := range listing.Devices {
		if d.Type == "part" {
			t.Errorf("%s is listed next to the disks, not under one", d.Path)
		}
	}
}

func TestVacateWorksFromTheInsideOut(t *testing.T) {
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	for _, name := range []string{"umount", "swapoff", "cryptsetup"} {
		fakeCommand(t, dir, name, `echo "`+name+` $*" >>`+calls)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	log, err := os.Create(filepath.Join(dir, "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()

	d := &diskInstall{log: log}
	d.vacate(blockDevice{Path: "/dev/sda", Type: "disk", Mountpoints: []string{""}, Children: []blockDevice{
		{Path: "/dev/sda1", Type: "part", Mountpoints: []string{"/run/media/nejen/Windows"}},
		{Path: "/dev/sda2", Type: "part", Mountpoints: []string{"[SWAP]"}},
		{Path: "/dev/sda3", Type: "part", Children: []blockDevice{
			{Path: "/dev/mapper/luks-1", Type: "crypt", Mountpoints: []string{"/run/media/nejen/data"}},
		}},
	}})
	got, _ := os.ReadFile(calls)
	want := "umount /run/media/nejen/Windows\nswapoff /dev/sda2\numount /run/media/nejen/data\ncryptsetup close luks-1\n"
	if string(got) != want {
		t.Errorf("ran:\n%swant:\n%s", got, want)
	}
}

func TestPartitionNames(t *testing.T) {
	for disk, want := range map[string]string{
		"/dev/sda":     "/dev/sda2",
		"/dev/vda":     "/dev/vda2",
		"/dev/nvme0n1": "/dev/nvme0n1p2",
		"/dev/mmcblk0": "/dev/mmcblk0p2",
	} {
		if got := partition(disk, 2); got != want {
			t.Errorf("partition(%q, 2) = %q, want %q", disk, got, want)
		}
	}
}

func TestDiskPlanCheck(t *testing.T) {
	disks, err := parseDisks([]byte(lsblkSample))
	if err != nil {
		t.Fatal(err)
	}
	good := diskPlan{Disk: "/dev/nvme0n1", User: "ana", Password: "x", Hostname: "nejen", Timezone: "Europe/Madrid", Keyboard: "es"}
	if err := good.check(disks); err != nil {
		t.Fatalf("a complete plan was refused: %v", err)
	}
	for what, change := range map[string]func(*diskPlan){
		"the live medium":       func(p *diskPlan) { p.Disk = "/dev/sda" },
		"no disk":               func(p *diskPlan) { p.Disk = "" },
		"an upper-case user":    func(p *diskPlan) { p.User = "Ana" },
		"a user with a colon":   func(p *diskPlan) { p.User = "ana:x" },
		"an empty password":     func(p *diskPlan) { p.Password = "" },
		"a two-line password":   func(p *diskPlan) { p.Password = "a\nroot:b" },
		"no passphrase":         func(p *diskPlan) { p.Encrypt = true },
		"a hostname with a dot": func(p *diskPlan) { p.Hostname = "a.b" },
		"a time zone directory": func(p *diskPlan) { p.Timezone = "Europe" },
		"a time zone outside":   func(p *diskPlan) { p.Timezone = "../../../etc/passwd" },
		"an unknown keyboard":   func(p *diskPlan) { p.Keyboard = "xx" },
	} {
		plan := good
		change(&plan)
		if plan.check(disks) == nil {
			t.Errorf("%s was accepted", what)
		}
	}
}

func TestLimineConf(t *testing.T) {
	plain := limineConf("ROOT", "")
	if !strings.Contains(plain, "cmdline: root=UUID=ROOT rootflags=subvol=@ rw quiet splash\n") {
		t.Errorf("plain root not found in:\n%s", plain)
	}
	if strings.Contains(plain, "rd.luks") {
		t.Errorf("an unencrypted install must not wait for a LUKS device:\n%s", plain)
	}
	encrypted := limineConf("ROOT", "LUKS")
	if n := strings.Count(encrypted, "rd.luks.name=LUKS=root rd.luks.options=LUKS=tries=0 root=/dev/mapper/root rootflags=subvol=@ rw"); n != 2 {
		t.Errorf("both entries need the encrypted root, found it in %d:\n%s", n, encrypted)
	}
}

func TestDiskHooksUnlockBeforeMounting(t *testing.T) {
	if strings.Contains(diskHooks(false), "sd-encrypt") {
		t.Error("sd-encrypt on an unencrypted disk")
	}
	hooks := strings.Fields(strings.Trim(strings.TrimPrefix(diskHooks(true), "HOOKS="), "()\n"))
	order := []string{"systemd", "keyboard", "autodetect", "sd-vconsole", "sd-encrypt", "filesystems"}
	last := -1
	for _, hook := range order {
		i := slices.Index(hooks, hook)
		if i <= last {
			t.Fatalf("%s is missing or out of order in %v", hook, hooks)
		}
		last = i
	}
}

// alpm splits Exec itself, without a shell, so the quoting has to survive that.
func TestLimineHookExec(t *testing.T) {
	_, exec, ok := strings.Cut(limineHook, "Exec = ")
	if !ok {
		t.Fatal("no Exec line")
	}
	words, err := alpmWordsplit(strings.TrimSpace(exec))
	if err != nil || len(words) != 3 || words[0] != "/usr/bin/bash" || words[1] != "-c" {
		t.Fatalf("alpmWordsplit = %q, %v", words, err)
	}
	if !strings.Contains(words[2], `"$(findmnt -no SOURCE /boot)"`) {
		t.Errorf("the quotes around the boot device were lost: %s", words[2])
	}
}
