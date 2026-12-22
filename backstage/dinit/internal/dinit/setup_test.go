package dinit

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func testAuthKey(t *testing.T, comment string) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))) + " " + comment
}

func TestReadParamsAuthKey(t *testing.T) {
	key := testAuthKey(t, "dpipe@host")
	p := filepath.Join(t.TempDir(), "params")
	line := "dclient.authkey=" + url.PathEscape(key) + " dclient.authkey=not%20a%20key\n"
	if err := os.WriteFile(p, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	got := readParams(p)
	if len(got.authKeys) != 1 || got.authKeys[0] != key {
		t.Errorf("authKeys = %q, want [%q]", got.authKeys, key)
	}
}

func TestWriteAuthorizedKeysKeepsUserKeys(t *testing.T) {
	home := t.TempDir()
	u := user{name: "me", uid: os.Getuid(), gid: os.Getgid(), home: home}
	mine := testAuthKey(t, "mine")
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".ssh", authKeysFile)
	if err := os.WriteFile(path, []byte(mine+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	first, second := testAuthKey(t, "old-host"), testAuthKey(t, "new-host")
	for _, k := range []string{first, second} {
		if err := writeAuthorizedKeys(u, []string{k}); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := authBlockBegin + "\n" + second + "\n" + authBlockEnd + "\n" + mine + "\n"
	if string(b) != want {
		t.Errorf("authorized_keys = %q, want %q", b, want)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", fi.Mode().Perm())
	}
}

func TestWriteAuthorizedKeysRefusesSymlink(t *testing.T) {
	home := t.TempDir()
	u := user{name: "me", uid: os.Getuid(), gid: os.Getgid(), home: home}
	target := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(target, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(home, ".ssh", authKeysFile)); err != nil {
		t.Fatal(err)
	}
	if err := writeAuthorizedKeys(u, []string{testAuthKey(t, "x")}); err == nil {
		t.Error("wrote through a symlinked authorized_keys")
	}
	if b, _ := os.ReadFile(target); string(b) != "untouched" {
		t.Errorf("symlink target changed to %q", b)
	}
}
