package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// A disk-booted guest gets the same key=value line a microvm finds on its
// cmdline, through fw_cfg, since its own bootloader owns the cmdline.
const (
	fwCfgParamsName = "opt/dummie/params"
	vmFwCfgParams   = vmRunDir + "/fwcfg-params"

	paramAuthKey = "dclient.authkey"
)

// Combined images first: -bios takes them as they are and the guest keeps its
// variables in memory, which systemd-boot's fallback loader does not need.
var firmwareCandidates = map[string][]string{
	"amd64": {
		"/usr/share/ovmf/OVMF.fd",
		"/usr/share/edk2/x64/OVMF.4m.fd",
		"/usr/share/edk2/x64/OVMF.fd",
		"/usr/share/qemu/edk2-x86_64-code.fd",
	},
	"arm64": {
		"/usr/share/qemu-efi-aarch64/QEMU_EFI.fd",
		"/usr/share/edk2/aarch64/QEMU_EFI.fd",
		"/usr/share/qemu/edk2-aarch64-code.fd",
	},
}

var bundledFirmware = map[string]string{
	"amd64": "edk2-x86_64-code.fd",
	"arm64": "edk2-aarch64-code.fd",
}

func defaultFirmware() (string, error) {
	paths := append([]string{}, firmwareCandidates[runtime.GOARCH]...)
	if p := qemuBundledFirmware(); p != "" {
		paths = append(paths, p)
	}
	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p, nil
		}
	}
	return "", fmt.Errorf("no UEFI firmware for disk boot in %s; install ovmf on debian or edk2-ovmf on arch, or pass --firmware",
		strings.Join(paths, ", "))
}

// qemuBundledFirmware is the edk2 build qemu installs next to itself, which is
// the only copy on a host whose qemu lives outside /usr, such as nix.
func qemuBundledFirmware() string {
	name, ok := bundledFirmware[runtime.GOARCH]
	if !ok {
		return ""
	}
	bin, err := exec.LookPath(qemuBinary())
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(bin); err == nil {
		bin = real
	}
	return filepath.Join(filepath.Dir(bin), "..", "share", "qemu", name)
}

func fwCfgParams(v vm, key string) string {
	line := v.GuestParams
	if key != "" {
		line = strings.TrimSpace(line + " " + paramAuthKey + "=" + url.PathEscape(key))
	}
	return line + "\n"
}

// writeFwCfgParams runs at every start, so a vm moved to another host gets that
// host's dpipe key.
func writeFwCfgParams(data string, v vm) error {
	key, err := readClientPubKey()
	if err != nil {
		return err
	}
	body := fwCfgParams(v, key)
	path := vmPath(data, v.ID, vmFwCfgParams)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// The run dir belongs to the vm's uid, so a link planted there is not followed.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(body); err != nil {
		f.Close()
		return err
	}
	if v.UID != 0 {
		if err := f.Chown(v.UID, v.UID); err != nil {
			f.Close()
			return err
		}
	}
	return f.Close()
}
