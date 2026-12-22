package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strings"
	"unicode/utf16"

	"golang.org/x/crypto/md4"

	"control/internal/db"
	"control/internal/proto"
)

// The RDP password is derived, never stored. It is recomputable for display from
// the proxy auth secret plus a per-VM nonce, and rotating it means replacing the
// nonce — so a leaked database row still carries no credential, and the generated
// dproxy config carries only the NT hash.
const (
	rdpPasswordLen  = 20
	rdpFallbackUser = "ubuntu"
)

// rdpGuestCredentials is the account the desktop logs into. Desktop images set
// that account's password to its own name (ubuntu, dummie); root has none, so a
// vm whose sessions land in root falls back to ubuntu.
func rdpGuestCredentials(sessionUser string) (user, password string) {
	name := loginName(sessionUser)
	if name == "" || name == proxyRemoteUser {
		name = rdpFallbackUser
	}
	return name, name
}

// vmSessionUser mirrors the session_user the proxy queries compute in sql.
func vmSessionUser(v db.Vm) string {
	if v.DefaultUser != "" {
		return v.DefaultUser
	}
	var spec proto.VMSpec
	if json.Unmarshal(v.Spec, &spec) != nil || spec.Image == nil {
		return ""
	}
	return spec.Image.User
}

// rdpPassword derives the password a caller types into their RDP client.
func rdpPassword(secret, vmID, nonce string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("rdp:" + vmID + ":" + nonce))
	// Crockford-style base32 without padding: unambiguous to read off a screen
	// and safe to type into a client that may mangle punctuation.
	enc := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(mac.Sum(nil))
	return strings.ToLower(enc[:rdpPasswordLen])
}

// rdpNTHash is MD4(UTF16-LE(password)), hex encoded. This is the only form of the
// password that leaves the control server: it is all dproxy needs to verify an
// NTLMv2 response, and it cannot be used to log into anything else.
func rdpNTHash(password string) string {
	u := utf16.Encode([]rune(password))
	b := make([]byte, len(u)*2)
	for i, r := range u {
		binary.LittleEndian.PutUint16(b[i*2:], r)
	}
	h := md4.New()
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}
