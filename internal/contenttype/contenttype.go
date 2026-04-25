package contenttype

import (
	"bytes"
	"mime"
	"net/http"
	"path"
	"strings"
)

func Detect(filePath string, headerContentType string, body []byte) string {
	if detected := detectStickerMime(body); detected != "" {
		return detected
	}
	if headerContentType != "" {
		contentType := strings.ToLower(strings.TrimSpace(strings.Split(headerContentType, ";")[0]))
		if contentType != "" && contentType != "application/octet-stream" && contentType != "binary/octet-stream" {
			return contentType
		}
	}
	if byHTTP := http.DetectContentType(body); byHTTP != "" && byHTTP != "application/octet-stream" {
		return byHTTP
	}
	if byExt := mime.TypeByExtension(strings.ToLower(path.Ext(filePath))); byExt != "" {
		return byExt
	}
	return "application/octet-stream"
}

func detectStickerMime(body []byte) string {
	if len(body) >= 12 && bytes.Equal(body[0:4], []byte("RIFF")) && bytes.Equal(body[8:12], []byte("WEBP")) {
		return "image/webp"
	}
	if len(body) >= 4 && bytes.Equal(body[0:4], []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		return "video/webm"
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return "application/json"
	}
	if len(body) >= 2 && body[0] == 0x1F && body[1] == 0x8B {
		return "application/gzip"
	}
	return ""
}
