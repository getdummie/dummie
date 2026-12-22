package main

import (
	"bytes"
	"io"
	"testing"
	"testing/iotest"
)

func TestCountingReaderKeepsHead(t *testing.T) {
	body := append([]byte("QFI\xfb\x00\x00\x00\x03"), bytes.Repeat([]byte{0xaa}, 4096)...)
	c := &countingReader{r: iotest.OneByteReader(bytes.NewReader(body))}
	if _, err := io.Copy(io.Discard, c); err != nil {
		t.Fatal(err)
	}
	if c.n != int64(len(body)) {
		t.Errorf("counted %d bytes, want %d", c.n, len(body))
	}
	if !bytes.Equal(c.head, body[:uploadHeadBytes]) {
		t.Errorf("head = %x, want %x", c.head, body[:uploadHeadBytes])
	}
	if !bytes.HasPrefix(c.head, qcow2Magic) {
		t.Error("a qcow2 header is not recognised")
	}
}
