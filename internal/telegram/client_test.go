package telegram

import "testing"

func TestStickerSetNotFound(t *testing.T) {
	tests := []string{
		"Bad Request: STICKERSET_INVALID",
		"Bad Request: sticker set invalid",
		"Bad Request: sticker set not found",
	}
	for _, tt := range tests {
		if !stickerSetNotFound(tt) {
			t.Fatalf("expected %q to be classified as not found", tt)
		}
	}
}

func TestStickerSetNotFoundIgnoresTransientErrors(t *testing.T) {
	tests := []string{
		"Too Many Requests: retry after 1",
		"Internal Server Error",
		"Bad Gateway",
	}
	for _, tt := range tests {
		if stickerSetNotFound(tt) {
			t.Fatalf("expected %q to stay transient", tt)
		}
	}
}
