package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"sticker_bot/internal/store"
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Init(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS sticker_packs (
	pack_name TEXT PRIMARY KEY,
	pack_exists BOOLEAN NOT NULL,
	title TEXT NOT NULL DEFAULT '',
	sticker_type TEXT NOT NULL DEFAULT '',
	raw_json BYTEA NOT NULL DEFAULT '',
	last_attempt_at TIMESTAMPTZ NOT NULL,
	fetched_at TIMESTAMPTZ
);
CREATE TABLE IF NOT EXISTS stickers (
	pack_name TEXT NOT NULL REFERENCES sticker_packs(pack_name) ON DELETE CASCADE,
	sticker_id TEXT NOT NULL,
	file_id TEXT NOT NULL,
	emoji TEXT NOT NULL DEFAULT '',
	file_blob BYTEA NOT NULL,
	file_mime TEXT NOT NULL DEFAULT '',
	thumbnail_blob BYTEA NOT NULL DEFAULT '',
	thumbnail_mime TEXT NOT NULL DEFAULT '',
	raw_json BYTEA NOT NULL DEFAULT '',
	PRIMARY KEY (pack_name, sticker_id)
);`)
	return err
}

func (s *Store) GetPack(ctx context.Context, name string) (store.Pack, error) {
	var pack store.Pack
	var fetchedAt sql.NullTime
	err := s.db.QueryRowContext(ctx, `
SELECT pack_name, pack_exists, title, sticker_type, raw_json, last_attempt_at, fetched_at
FROM sticker_packs
WHERE pack_name = $1`, name).Scan(
		&pack.Name,
		&pack.Exists,
		&pack.Title,
		&pack.StickerType,
		&pack.RawJSON,
		&pack.LastAttemptAt,
		&fetchedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Pack{}, store.ErrPackNotFound
	}
	if err != nil {
		return store.Pack{}, err
	}
	if fetchedAt.Valid {
		pack.FetchedAt = fetchedAt.Time
	}
	return pack, nil
}

func (s *Store) SavePackMissing(ctx context.Context, name string, attemptedAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)

	if _, err := tx.ExecContext(ctx, `
INSERT INTO sticker_packs (pack_name, pack_exists, title, sticker_type, raw_json, last_attempt_at, fetched_at)
VALUES ($1, false, '', '', '', $2, NULL)
ON CONFLICT (pack_name) DO UPDATE SET
	pack_exists = excluded.pack_exists,
	title = excluded.title,
	sticker_type = excluded.sticker_type,
	raw_json = excluded.raw_json,
	last_attempt_at = excluded.last_attempt_at,
	fetched_at = excluded.fetched_at`, name, attemptedAt); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM stickers WHERE pack_name = $1`, name); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SavePackWithStickers(ctx context.Context, pack store.Pack, stickers []store.Sticker) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)

	if _, err := tx.ExecContext(ctx, `
INSERT INTO sticker_packs (pack_name, pack_exists, title, sticker_type, raw_json, last_attempt_at, fetched_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (pack_name) DO UPDATE SET
	pack_exists = excluded.pack_exists,
	title = excluded.title,
	sticker_type = excluded.sticker_type,
	raw_json = excluded.raw_json,
	last_attempt_at = excluded.last_attempt_at,
	fetched_at = excluded.fetched_at`,
		pack.Name, pack.Exists, pack.Title, pack.StickerType, bytesOrEmpty(pack.RawJSON), pack.LastAttemptAt, pack.FetchedAt); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM stickers WHERE pack_name = $1`, pack.Name); err != nil {
		return err
	}
	for _, sticker := range stickers {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO stickers (
	pack_name, sticker_id, file_id, emoji, file_blob, file_mime, thumbnail_blob, thumbnail_mime, raw_json
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			sticker.PackName,
			sticker.ID,
			sticker.FileID,
			sticker.Emoji,
			bytesOrEmpty(sticker.FileBlob),
			sticker.FileMime,
			bytesOrEmpty(sticker.ThumbnailBlob),
			sticker.ThumbnailMime,
			bytesOrEmpty(sticker.RawJSON),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetSticker(ctx context.Context, packName, stickerID string) (store.Sticker, error) {
	var sticker store.Sticker
	err := s.db.QueryRowContext(ctx, `
SELECT pack_name, sticker_id, file_id, emoji, file_blob, file_mime, thumbnail_blob, thumbnail_mime, raw_json
FROM stickers
WHERE pack_name = $1 AND sticker_id = $2`, packName, stickerID).Scan(
		&sticker.PackName,
		&sticker.ID,
		&sticker.FileID,
		&sticker.Emoji,
		&sticker.FileBlob,
		&sticker.FileMime,
		&sticker.ThumbnailBlob,
		&sticker.ThumbnailMime,
		&sticker.RawJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Sticker{}, store.ErrStickerNotFound
	}
	if err != nil {
		return store.Sticker{}, err
	}
	return sticker, nil
}

func (s *Store) ListStickers(ctx context.Context, packName string) ([]store.Sticker, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT pack_name, sticker_id, file_id, emoji, file_mime, thumbnail_mime, raw_json
FROM stickers
WHERE pack_name = $1
ORDER BY sticker_id`, packName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stickers []store.Sticker
	for rows.Next() {
		var sticker store.Sticker
		if err := rows.Scan(
			&sticker.PackName,
			&sticker.ID,
			&sticker.FileID,
			&sticker.Emoji,
			&sticker.FileMime,
			&sticker.ThumbnailMime,
			&sticker.RawJSON,
		); err != nil {
			return nil, err
		}
		stickers = append(stickers, sticker)
	}
	return stickers, rows.Err()
}

func rollback(tx *sql.Tx) {
	_ = tx.Rollback()
}

func bytesOrEmpty(value []byte) []byte {
	if value == nil {
		return []byte{}
	}
	return value
}
