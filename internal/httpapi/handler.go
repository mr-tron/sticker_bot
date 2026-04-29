package httpapi

import (
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"sticker_bot/internal/app"
	"sticker_bot/internal/contenttype"
	"sticker_bot/internal/store"
)

var packNameRE = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

type Handler struct {
	service *app.Service
	logger  *slog.Logger
}

func NewHandler(service *app.Service, logger *slog.Logger) http.Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == "/" {
		h.handleIndex(w, r)
		return
	}

	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 1 {
		packName, ok := pathSegment(w, parts[0])
		if !ok {
			return
		}
		h.handlePack(w, r, packName)
		return
	}
	if len(parts) == 3 {
		packName, ok := pathSegment(w, parts[0])
		if !ok {
			return
		}
		stickerID, ok := pathSegment(w, parts[1])
		if !ok {
			return
		}
		switch parts[2] {
		case "file":
			h.handleStickerFile(w, r, packName, stickerID, false)
			return
		case "thumbnail":
			h.handleStickerFile(w, r, packName, stickerID, true)
			return
		}
	}
	http.NotFound(w, r)
}

func (h *Handler) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	data := struct {
		Host string
	}{
		Host: r.Host,
	}
	if err := indexTemplate.Execute(w, data); err != nil {
		h.logger.Error("render index", "error", err)
	}
}

func (h *Handler) handlePack(w http.ResponseWriter, r *http.Request, packName string) {
	if !validPackName(packName) {
		http.Error(w, "bad pack name", http.StatusBadRequest)
		return
	}
	pack, err := h.service.EnsurePack(r.Context(), packName)
	if err != nil {
		h.writeError(w, err)
		return
	}
	if !pack.Exists {
		http.NotFound(w, r)
		return
	}
	stickers, err := h.service.ListStickers(r.Context(), packName)
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Name        string            `json:"name"`
		Exists      bool              `json:"exists"`
		Title       string            `json:"title,omitempty"`
		StickerType string            `json:"sticker_type,omitempty"`
		Stickers    []stickerResponse `json:"stickers"`
	}{
		Name:        pack.Name,
		Exists:      pack.Exists,
		Title:       pack.Title,
		StickerType: pack.StickerType,
		Stickers:    makeStickerResponses(pack.Name, stickers),
	})
}

func (h *Handler) handleStickerFile(w http.ResponseWriter, r *http.Request, packName, stickerID string, thumbnail bool) {
	if !validPackName(packName) || stickerID == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	sticker, err := h.service.GetSticker(r.Context(), packName, stickerID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	body := sticker.FileBlob
	contentType := sticker.FileMime
	if thumbnail {
		body = sticker.ThumbnailBlob
		contentType = sticker.ThumbnailMime
	}
	if len(body) == 0 {
		http.NotFound(w, r)
		return
	}
	contentType = contenttype.Detect("", contentType, body)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(body)
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrPackNotFound), errors.Is(err, store.ErrStickerNotFound):
		http.NotFound(w, nil)
	default:
		h.logger.Error("request failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

func validPackName(name string) bool {
	return packNameRE.MatchString(name)
}

func pathSegment(w http.ResponseWriter, value string) (string, bool) {
	decoded, err := url.PathUnescape(value)
	if err != nil {
		http.Error(w, "bad path", http.StatusBadRequest)
		return "", false
	}
	return decoded, true
}

type stickerResponse struct {
	ID            string `json:"id"`
	FileID        string `json:"file_id"`
	Emoji         string `json:"emoji,omitempty"`
	FileMime      string `json:"file_mime,omitempty"`
	ThumbnailMIME string `json:"thumbnail_mime,omitempty"`
	FileURL       string `json:"file_url"`
	ThumbnailURL  string `json:"thumbnail_url,omitempty"`
}

func makeStickerResponses(packName string, stickers []store.Sticker) []stickerResponse {
	responses := make([]stickerResponse, 0, len(stickers))
	for _, sticker := range stickers {
		baseURL := "/" + url.PathEscape(packName) + "/" + url.PathEscape(sticker.ID)
		response := stickerResponse{
			ID:       sticker.ID,
			FileID:   sticker.FileID,
			Emoji:    sticker.Emoji,
			FileMime: sticker.FileMime,
			FileURL:  baseURL + "/file",
		}
		if sticker.ThumbnailMime != "" {
			response.ThumbnailMIME = sticker.ThumbnailMime
			response.ThumbnailURL = baseURL + "/thumbnail"
		}
		responses = append(responses, response)
	}
	return responses
}

var indexTemplate = template.Must(template.New("index").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Telegram sticker proxy</title>
  <style>
    body { margin: 0; font: 16px/1.5 system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; color: #17202a; background: #f7f8fa; }
    main { max-width: 860px; margin: 0 auto; padding: 40px 20px; }
    h1 { margin: 0 0 12px; font-size: 32px; line-height: 1.15; }
    h2 { margin: 32px 0 10px; font-size: 20px; }
    p { margin: 0 0 14px; }
    code, pre { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
    code { background: #eef1f4; padding: 2px 5px; border-radius: 5px; }
    pre { overflow-x: auto; background: #111827; color: #f9fafb; padding: 16px; border-radius: 8px; }
    a { color: #075fb8; }
  </style>
</head>
<body>
  <main>
    <h1>Telegram sticker proxy</h1>
    <p>This service fetches public Telegram sticker packs through the Telegram Bot API, caches sticker files, and exposes them as regular HTTPS URLs.</p>

    <h2>Example</h2>
    <p>For the Telegram sticker pack <a href="https://t.me/addstickers/TofPaintSafe">https://t.me/addstickers/TofPaintSafe</a>, the pack name is <code>TofPaintSafe</code>.</p>
    <pre>GET https://stickers.from.tg/TofPaintSafe</pre>
    <p>Open the proxied pack index: <a href="https://stickers.from.tg/TofPaintSafe">https://stickers.from.tg/TofPaintSafe</a></p>
    <p>The response contains sticker pack metadata and ready-to-use file links:</p>
    <pre>{
  "name": "TofPaintSafe",
  "exists": true,
  "title": "...",
  "sticker_type": "...",
  "stickers": [
    {
      "id": "...",
      "emoji": "...",
      "file_url": "/TofPaintSafe/.../file",
      "thumbnail_url": "/TofPaintSafe/.../thumbnail"
    }
  ]
}</pre>

    <h2>Endpoints</h2>
    <pre>GET https://stickers.from.tg/{pack_name}
GET https://stickers.from.tg/{pack_name}/{sticker_id}/file
GET https://stickers.from.tg/{pack_name}/{sticker_id}/thumbnail</pre>
    <p>Open one sticker file directly: <a href="https://stickers.from.tg/TofPaintSafe/AgADfAEAAki6kgc/file">https://stickers.from.tg/TofPaintSafe/AgADfAEAAki6kgc/file</a></p>

    <footer>
      <p>Special thanks to Peskar for his assistance with the domain registration.</p>
    </footer>
  </main>
</body>
</html>`))
