package receipt

import "github.com/skip2/go-qrcode"

// QR returns a PNG of the same complete receipt as Link. It contains a secret;
// callers must not log or upload it to an external image service.
func (r Receipt) QR() ([]byte, error) {
	if e := r.validate(); e != nil {
		return nil, e
	}
	return qrcode.Encode(r.Link(), qrcode.Medium, 512)
}
