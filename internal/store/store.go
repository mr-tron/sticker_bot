package store

import (
	"context"
	"errors"
	"time"
)

var (
	ErrPackNotFound    = errors.New("sticker pack not found")
	ErrStickerNotFound = errors.New("sticker not found")
)

type Pack struct {
	Name          string
	Exists        bool
	Title         string
	StickerType   string
	RawJSON       []byte
	LastAttemptAt time.Time
	FetchedAt     time.Time
}

type Sticker struct {
	PackName      string
	ID            string
	FileID        string
	Emoji         string
	FileBlob      []byte
	FileMime      string
	ThumbnailBlob []byte
	ThumbnailMime string
	RawJSON       []byte
}

type Store interface {
	Init(context.Context) error
	GetPack(context.Context, string) (Pack, error)
	SavePackMissing(context.Context, string, time.Time) error
	SavePackWithStickers(context.Context, Pack, []Sticker) error
	ListStickers(context.Context, string) ([]Sticker, error)
	GetSticker(context.Context, string, string) (Sticker, error)
}
