package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
)

var ErrNotFound = errors.New("telegram sticker set not found")

type Client struct {
	token    string
	apiBase  string
	fileBase string
	http     *http.Client
}

func NewClient(token, apiBase, fileBase string, httpClient *http.Client) *Client {
	return &Client{
		token:    token,
		apiBase:  strings.TrimRight(apiBase, "/"),
		fileBase: strings.TrimRight(fileBase, "/"),
		http:     httpClient,
	}
}

type StickerSet struct {
	Name        string    `json:"name"`
	Title       string    `json:"title"`
	StickerType string    `json:"sticker_type"`
	Stickers    []Sticker `json:"stickers"`
}

type Sticker struct {
	FileID       string     `json:"file_id"`
	FileUniqueID string     `json:"file_unique_id"`
	Type         string     `json:"type"`
	Emoji        string     `json:"emoji"`
	Thumbnail    *PhotoSize `json:"thumbnail"`
}

type PhotoSize struct {
	FileID       string `json:"file_id"`
	FileUniqueID string `json:"file_unique_id"`
}

type File struct {
	FileID       string `json:"file_id"`
	FileUniqueID string `json:"file_unique_id"`
	FilePath     string `json:"file_path"`
}

func (c *Client) GetStickerSet(ctx context.Context, name string) (StickerSet, []byte, error) {
	var response struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := c.postJSON(ctx, "getStickerSet", map[string]string{"name": name}, &response); err != nil {
		return StickerSet{}, nil, err
	}
	if !response.OK {
		if stickerSetNotFound(response.Description) {
			return StickerSet{}, nil, ErrNotFound
		}
		return StickerSet{}, nil, fmt.Errorf("telegram getStickerSet: %s", response.Description)
	}
	var set StickerSet
	if err := json.Unmarshal(response.Result, &set); err != nil {
		return StickerSet{}, nil, err
	}
	return set, response.Result, nil
}

func stickerSetNotFound(description string) bool {
	description = strings.ToLower(description)
	return strings.Contains(description, "not found") ||
		strings.Contains(description, "stickerset_invalid") ||
		strings.Contains(description, "sticker set invalid")
}

func (c *Client) GetFile(ctx context.Context, fileID string) (File, error) {
	var response struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      File   `json:"result"`
	}
	if err := c.postJSON(ctx, "getFile", map[string]string{"file_id": fileID}, &response); err != nil {
		return File{}, err
	}
	if !response.OK {
		return File{}, fmt.Errorf("telegram getFile: %s", response.Description)
	}
	return response.Result, nil
}

func (c *Client) DownloadFile(ctx context.Context, filePath string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.fileBase+"/bot"+c.token+"/"+filePath, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("telegram download: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = mime.TypeByExtension(path.Ext(filePath))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return body, contentType, nil
}

func (c *Client) postJSON(ctx context.Context, method string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBase+"/bot"+c.token+"/"+method, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("telegram %s: status %d", method, resp.StatusCode)
		}
		return err
	}
	return nil
}
