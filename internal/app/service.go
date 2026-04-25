package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"sticker_bot/internal/store"
	"sticker_bot/internal/telegram"
)

type TelegramClient interface {
	GetStickerSet(context.Context, string) (telegram.StickerSet, []byte, error)
	GetFile(context.Context, string) (telegram.File, error)
	DownloadFile(context.Context, string) ([]byte, string, error)
}

type Service struct {
	store   store.Store
	tg      TelegramClient
	logger  *slog.Logger
	limiter *rate.Limiter

	mu       sync.Mutex
	inflight map[string]*fetchCall
}

type fetchCall struct {
	done chan struct{}
	err  error
}

func NewService(st store.Store, tg TelegramClient, logger *slog.Logger, telegramRPS float64) *Service {
	return &Service{
		store:    st,
		tg:       tg,
		logger:   logger,
		limiter:  rate.NewLimiter(rate.Limit(telegramRPS), 1),
		inflight: make(map[string]*fetchCall),
	}
}

func (s *Service) EnsurePack(ctx context.Context, packName string) (store.Pack, error) {
	pack, err := s.store.GetPack(ctx, packName)
	if err == nil {
		return pack, nil
	}
	if !errors.Is(err, store.ErrPackNotFound) {
		return store.Pack{}, err
	}

	if err := s.fetchPackDedup(ctx, packName); err != nil {
		return store.Pack{}, err
	}
	return s.store.GetPack(ctx, packName)
}

func (s *Service) GetSticker(ctx context.Context, packName, stickerID string) (store.Sticker, error) {
	if _, err := s.EnsurePack(ctx, packName); err != nil {
		return store.Sticker{}, err
	}
	return s.store.GetSticker(ctx, packName, stickerID)
}

func (s *Service) ListStickers(ctx context.Context, packName string) ([]store.Sticker, error) {
	pack, err := s.EnsurePack(ctx, packName)
	if err != nil {
		return nil, err
	}
	if !pack.Exists {
		return nil, store.ErrPackNotFound
	}
	return s.store.ListStickers(ctx, packName)
}

func (s *Service) fetchPackDedup(ctx context.Context, packName string) error {
	s.mu.Lock()
	if call := s.inflight[packName]; call != nil {
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-call.done:
			return call.err
		}
	}
	call := &fetchCall{done: make(chan struct{})}
	s.inflight[packName] = call
	s.mu.Unlock()

	call.err = s.fetchPack(ctx, packName)
	close(call.done)

	s.mu.Lock()
	delete(s.inflight, packName)
	s.mu.Unlock()
	return call.err
}

func (s *Service) fetchPack(ctx context.Context, packName string) error {
	attemptAt := time.Now().UTC()
	s.logger.Info("fetch sticker pack from telegram", "pack", packName)

	if err := s.waitTelegram(ctx); err != nil {
		return err
	}
	set, rawSet, err := s.tg.GetStickerSet(ctx, packName)
	if errors.Is(err, telegram.ErrNotFound) {
		s.logger.Info("telegram sticker pack missing", "pack", packName)
		return s.store.SavePackMissing(ctx, packName, attemptAt)
	}
	if err != nil {
		return err
	}

	stickers := make([]store.Sticker, 0, len(set.Stickers))
	for _, tgSticker := range set.Stickers {
		rawSticker, err := json.Marshal(tgSticker)
		if err != nil {
			return err
		}
		sticker := store.Sticker{
			PackName: packName,
			ID:       tgSticker.FileUniqueID,
			FileID:   tgSticker.FileID,
			Emoji:    tgSticker.Emoji,
			RawJSON:  rawSticker,
		}

		if err := s.waitTelegram(ctx); err != nil {
			return err
		}
		file, err := s.tg.GetFile(ctx, tgSticker.FileID)
		if err != nil {
			return err
		}
		if err := s.waitTelegram(ctx); err != nil {
			return err
		}
		sticker.FileBlob, sticker.FileMime, err = s.tg.DownloadFile(ctx, file.FilePath)
		if err != nil {
			return err
		}

		if tgSticker.Thumbnail != nil {
			if err := s.waitTelegram(ctx); err != nil {
				return err
			}
			thumb, err := s.tg.GetFile(ctx, tgSticker.Thumbnail.FileID)
			if err != nil {
				return err
			}
			if err := s.waitTelegram(ctx); err != nil {
				return err
			}
			sticker.ThumbnailBlob, sticker.ThumbnailMime, err = s.tg.DownloadFile(ctx, thumb.FilePath)
			if err != nil {
				return err
			}
		}
		stickers = append(stickers, sticker)
	}

	pack := store.Pack{
		Name:          packName,
		Exists:        true,
		Title:         set.Title,
		StickerType:   set.StickerType,
		RawJSON:       rawSet,
		LastAttemptAt: attemptAt,
		FetchedAt:     time.Now().UTC(),
	}
	return s.store.SavePackWithStickers(ctx, pack, stickers)
}

func (s *Service) waitTelegram(ctx context.Context) error {
	return s.limiter.Wait(ctx)
}
