package contenttype

import "testing"

func TestDetectWebP(t *testing.T) {
	body := []byte{'R', 'I', 'F', 'F', 0, 0, 0, 0, 'W', 'E', 'B', 'P'}
	if got := Detect("sticker.webp", "application/octet-stream", body); got != "image/webp" {
		t.Fatalf("mime = %q, want image/webp", got)
	}
}

func TestDetectWebM(t *testing.T) {
	body := []byte{0x1A, 0x45, 0xDF, 0xA3, 0, 0, 0, 0}
	if got := Detect("sticker.webm", "application/octet-stream", body); got != "video/webm" {
		t.Fatalf("mime = %q, want video/webm", got)
	}
}

func TestDetectKeepsSpecificHeader(t *testing.T) {
	if got := Detect("sticker.bin", "image/png; charset=binary", []byte{1, 2, 3}); got != "image/png" {
		t.Fatalf("mime = %q, want image/png", got)
	}
}
