package receipt

import (
	"bytes"
	"encoding/hex"
	"github.com/liyue201/goqr"
	"image/png"
	"strings"
	"testing"
)

func TestReceiptRoundTripAndSecretSeparation(t *testing.T) {
	r, err := New("https://clip.example")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Words) != 12 {
		t.Fatal("word count")
	}
	for _, value := range []string{r.Text(), r.Link()} {
		p, err := Parse(value)
		if err != nil || p.Text() != r.Text() {
			t.Fatal("roundtrip", err)
		}
	}
	key, claim, err := r.Keys()
	if err != nil || bytes.Equal(key, claim) || len(key) != 32 || len(claim) != 32 {
		t.Fatal("derivation")
	}
	if strings.Contains(r.Link(), "?secret") {
		t.Fatal("query secret")
	}
	r.ID = "AAAAAAAAAAAAAAAAAAAAAA"
	key2, _, _ := r.Keys()
	if bytes.Equal(key, key2) {
		t.Fatal("ID not bound")
	}
}
func TestRejectMalformedAndWeakReceipts(t *testing.T) {
	for _, s := range []string{"123456", "kyrin1 https://clip.example id apple", "https://clip.example/receive?secret=123456", "https://evil.example/receive#kyrin1 https://clip.example id apple"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}
func TestKnownDerivationVector(t *testing.T) {
	r := Receipt{Origin: "https://clip.example", ID: "AAAAAAAAAAAAAAAAAAAAAA", Words: strings.Fields("abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon")}
	key, claim, e := r.Keys()
	if e != nil {
		t.Fatal(e)
	}
	if hex.EncodeToString(key) != "0142a02919e42034737f579a06e061e6e09c54d251cd1a171aaa03f864da5990" || hex.EncodeToString(claim) != "ea6295e7eab7e8fa372938a3f363e075f2cb1947d24d251f3fa7458e6408abe7" {
		t.Fatalf("vector mismatch %x %x", key, claim)
	}
}
func TestQRDecodesToCompleteReceiptLink(t *testing.T) {
	r, e := New("https://clip.example")
	if e != nil {
		t.Fatal(e)
	}
	raw, e := r.QR()
	if e != nil {
		t.Fatal(e)
	}
	img, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	codes, e := goqr.Recognize(img)
	if e != nil || len(codes) != 1 || string(codes[0].Payload) != r.Link() {
		t.Fatalf("QR roundtrip: %v", e)
	}
}
