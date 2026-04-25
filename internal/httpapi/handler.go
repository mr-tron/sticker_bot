package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"sticker_bot/internal/app"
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
	if !strings.HasPrefix(r.URL.Path, "/stickerpack/") {
		http.NotFound(w, r)
		return
	}

	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/stickerpack/"), "/")
	if len(parts) == 1 {
		h.handlePack(w, r, parts[0])
		return
	}
	if len(parts) == 3 {
		switch parts[2] {
		case "file":
			h.handleStickerFile(w, r, parts[0], parts[1], false)
			return
		case "thumbnail":
			h.handleStickerFile(w, r, parts[0], parts[1], true)
			return
		}
	}
	http.NotFound(w, r)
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
	if contentType == "" {
		contentType = "application/octet-stream"
	}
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
		baseURL := "/stickerpack/" + packName + "/" + sticker.ID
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
