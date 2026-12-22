package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFwCfgParams(t *testing.T) {
	v := vm{GuestParams: "dclient.git.name=Jane%20Doe"}
	got := fwCfgParams(v, "ssh-ed25519 AAAAC3Nza/x+y= dpipe@host")
	want := "dclient.git.name=Jane%20Doe dclient.authkey=ssh-ed25519%20AAAAC3Nza%2Fx+y=%20dpipe@host\n"
	if got != want {
		t.Errorf("fwCfgParams = %q, want %q", got, want)
	}
	if got := fwCfgParams(vm{}, ""); got != "\n" {
		t.Errorf("empty fwCfgParams = %q", got)
	}
}

func TestWriteFwCfgParamsReplacesPlantedLink(t *testing.T) {
	data := t.TempDir()
	v := vm{ID: "abc123"}
	if err := os.MkdirAll(vmPath(data, v.ID, vmRunDir), 0o700); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, vmPath(data, v.ID, vmFwCfgParams)); err != nil {
		t.Fatal(err)
	}
	if err := writeFwCfgParams(data, v); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "untouched" {
		t.Errorf("wrote through the link: %q", b)
	}
	fi, err := os.Lstat(vmPath(data, v.ID, vmFwCfgParams))
	if err != nil || !fi.Mode().IsRegular() {
		t.Errorf("params file is not a regular file: %v %v", fi, err)
	}
}

func TestQEMUArgsRebootAndPanic(t *testing.T) {
	for _, boot := range []bootMode{bootDirect, bootDisk} {
		args := qemuArgs("/data", vm{ID: "abc123", Boot: boot, CPUs: 1, MemoryMiB: 256, Kernel: "/k", Disk: "/d"}, true)
		joined := strings.Join(args, " ")
		if slices.Contains(args, "-no-reboot") {
			t.Errorf("%s: a guest reboot must reset, not exit", boot)
		}
		if !strings.Contains(joined, "-action panic=exit-failure") || !strings.Contains(joined, "-device "+panicDevice()) {
			t.Errorf("%s: no pvpanic exit in %s", boot, joined)
		}
		hasFwCfg := strings.Contains(joined, "-fw_cfg name="+fwCfgParamsName+",file=")
		if hasFwCfg != (boot == bootDisk) {
			t.Errorf("%s: fw_cfg present = %v", boot, hasFwCfg)
		}
	}
}
