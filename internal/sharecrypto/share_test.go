package sharecrypto

import (
	"bytes"
	"testing"
)

func TestAuthenticatedTextRoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{3}, 32)
	body, err := Seal("https://example.com", "entry", []byte("秘密\n"), key)
	if err != nil {
		t.Fatal(err)
	}
	text, err := Open(body, key)
	if err != nil || string(text) != "秘密\n" {
		t.Fatalf("%q %v", text, err)
	}
	body.ID = "other"
	if text, err = Open(body, key); err == nil || len(text) != 0 {
		t.Fatal("unauthenticated bytes returned")
	}
}
func TestMalformedShareRejected(t *testing.T) {
	for _, key := range [][]byte{nil, {1}} {
		if _, err := Seal("https://example.com", "entry", []byte("a"), key); err == nil {
			t.Fatal("bad key")
		}
	}
	if _, err := Seal("https://example.com", "entry", []byte{0xff}, make([]byte, 32)); err == nil {
		t.Fatal("bad UTF8")
	}
}
