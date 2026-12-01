package protocol

import "testing"

func TestRequestSignatureBindsEveryScope(t *testing.T) {
	a := Request{Version: 1, Instance: "https://clip.example", Account: "a", Challenge: "c", Method: "POST", Path: "/api/v1/entries", BodyDigest: "abc"}
	want := `{"version":1,"instance":"https://clip.example","account":"a","challenge":"c","method":"POST","path":"/api/v1/entries","body_digest":"abc"}`
	got, err := a.Canonical()
	if err != nil || string(got) != want {
		t.Fatalf("canonical: %s %v", got, err)
	}
	for _, field := range []string{"instance", "account", "challenge", "method", "path", "digest"} {
		b := a
		switch field {
		case "instance":
			b.Instance = "https://other.example"
		case "account":
			b.Account = "b"
		case "challenge":
			b.Challenge = "d"
		case "method":
			b.Method = "DELETE"
		case "path":
			b.Path = "/api/v1/devices"
		case "digest":
			b.BodyDigest = "def"
		}
		v, err := b.Canonical()
		if err != nil || string(v) == string(got) {
			t.Fatalf("unbound %s", field)
		}
	}
}
func TestOriginRejectsCredentialOrSecretBearingLocations(t *testing.T) {
	for _, s := range []string{"http://example.com", "https://user:pass@example.com", "https://example.com/path", "https://example.com?secret=x", "https://example.com#x", "file:///tmp/a", "https://:443", "https://example.com:999999"} {
		if _, err := Origin(s, false); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
	if _, err := Origin("http://127.0.0.1:8080", true); err != nil {
		t.Fatal(err)
	}
	if _, err := Origin("http://0.0.0.0:8080", true); err == nil {
		t.Fatal("development permitted nonloopback")
	}
}
