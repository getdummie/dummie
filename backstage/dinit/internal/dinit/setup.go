package dinit

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
)

// FwCfgParamsPath is where a disk-booted guest finds what a microvm reads from
// /proc/cmdline: dclient passes the same line as -fw_cfg name=opt/dummie/params.
const FwCfgParamsPath = "/sys/firmware/qemu_fw_cfg/by_name/opt/dummie/params/raw"

const (
	authBlockBegin = "# >>> dinit: written by dclient on every boot, edits here are lost >>>"
	authBlockEnd   = "# <<< dinit <<<"
)

// RunSetup is the disk-boot counterpart of Run: the guest's own init owns the
// network, so this only applies the per-vm identity dclient sent.
func RunSetup(args []string) int {
	fs := flag.NewFlagSet("dinit setup", flag.ContinueOnError)
	name := fs.String("user", "", "the guest's login user")
	path := fs.String("params", FwCfgParamsPath, "file holding dclient's key=value parameters")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *name == "" {
		fmt.Fprintln(os.Stderr, "dinit setup: --user is required")
		return 2
	}
	log.SetFlags(0)
	log.SetPrefix("dinit setup: ")

	u, ok := lookupUser(*name)
	if !ok {
		log.Printf("no user %q in %s", *name, passwdPath)
		return 1
	}
	if _, err := os.Stat(*path); err != nil {
		log.Printf("no parameters from dclient (%v); nothing to apply", err)
		return 0
	}
	p := readParams(*path)

	failed := false
	if len(p.authKeys) > 0 {
		for _, acct := range accountsFor(u) {
			if err := writeAuthorizedKeys(acct, p.authKeys); err != nil {
				log.Printf("could not write authorized keys for %s: %v", acct.name, err)
				failed = true
			} else {
				log.Printf("authorized %d key(s) for %s", len(p.authKeys), acct.name)
			}
		}
	}
	configureGit(p, imageConfig{User: u.name, Env: inheritedPath()})
	if failed {
		return 1
	}
	return 0
}

func accountsFor(u user) []user {
	out := []user{u}
	if root, ok := lookupUser("root"); ok && u.name != "root" {
		out = append(out, root)
	}
	return out
}

func inheritedPath() []string {
	if v := os.Getenv("PATH"); v != "" {
		return []string{"PATH=" + v}
	}
	return nil
}

func parseAuthKeys(v string) ([]string, error) {
	var keys []string
	for _, line := range strings.Split(v, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line)); err != nil {
			return nil, fmt.Errorf("%q: %w", line, err)
		}
		keys = append(keys, line)
	}
	return keys, nil
}

// writeAuthorizedKeys replaces only dinit's block, so keys the user added stay.
// It runs as root in a home the user controls: symlinks are refused and the
// file is swapped in by rename, never written through.
func writeAuthorizedKeys(u user, keys []string) error {
	if u.home == "" || u.home == "/" {
		return errors.New("the user has no home directory")
	}
	dir := filepath.Join(u.home, ".ssh")
	if err := ensureOwnedDir(dir, u); err != nil {
		return err
	}
	path := filepath.Join(dir, authKeysFile)
	var old []byte
	if fi, err := os.Lstat(path); err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		if old, err = os.ReadFile(path); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	body := replaceAuthBlock(old, keys)
	if bytes.Equal(body, old) {
		return nil
	}
	tmp, err := os.CreateTemp(dir, ".authorized_keys.")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chown(u.uid, u.gid); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func ensureOwnedDir(dir string, u user) error {
	fi, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		if err := os.Mkdir(dir, 0o700); err != nil {
			return err
		}
		return os.Lchown(dir, u.uid, u.gid)
	}
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	return nil
}

func replaceAuthBlock(old []byte, keys []string) []byte {
	var kept []string
	inBlock := false
	for _, line := range strings.Split(string(old), "\n") {
		switch {
		case line == authBlockBegin:
			inBlock = true
		case line == authBlockEnd:
			inBlock = false
		case !inBlock:
			kept = append(kept, line)
		}
	}
	rest := strings.TrimRight(strings.Join(kept, "\n"), "\n")
	var b strings.Builder
	b.WriteString(authBlockBegin + "\n")
	for _, k := range keys {
		b.WriteString(k + "\n")
	}
	b.WriteString(authBlockEnd + "\n")
	if rest != "" {
		b.WriteString(rest + "\n")
	}
	return []byte(b.String())
}
