package ydb

import (
	"context"
	"errors"
	"time"

	ydbsdk "github.com/ydb-platform/ydb-go-sdk/v3"
	"github.com/ydb-platform/ydb-go-sdk/v3/query"

	"sticker_bot/internal/store"
)

type Store struct {
	db *ydbsdk.Driver
}

func New(db *ydbsdk.Driver) *Store {
	return &Store{db: db}
}

func (s *Store) Init(ctx context.Context) error {
	if err := s.db.Query().Exec(ctx, `
CREATE TABLE IF NOT EXISTS sticker_packs (
	pack_name Text NOT NULL,
	pack_exists Bool NOT NULL,
	title Text NOT NULL,
	sticker_type Text NOT NULL,
	raw_json Bytes NOT NULL,
	last_attempt_at Timestamp NOT NULL,
	fetched_at Timestamp NOT NULL,
	PRIMARY KEY (pack_name)
);`, query.WithIdempotent()); err != nil {
		return err
	}
	return s.db.Query().Exec(ctx, `
CREATE TABLE IF NOT EXISTS stickers (
	pack_name Text NOT NULL,
	sticker_id Text NOT NULL,
	file_id Text NOT NULL,
	emoji Text NOT NULL,
	file_blob Bytes NOT NULL,
	file_mime Text NOT NULL,
	thumbnail_blob Bytes NOT NULL,
	thumbnail_mime Text NOT NULL,
	raw_json Bytes NOT NULL,
	PRIMARY KEY (pack_name, sticker_id)
);`, query.WithIdempotent())
}

func (s *Store) GetPack(ctx context.Context, name string) (store.Pack, error) {
	var pack store.Pack
	row, err := s.db.Query().QueryRow(ctx, `
DECLARE $pack_name AS Text;

SELECT pack_name, pack_exists, title, sticker_type, raw_json, last_attempt_at, fetched_at
FROM sticker_packs
WHERE pack_name = $pack_name;`,
		query.WithParameters(
			ydbsdk.ParamsBuilder().
				Param("$pack_name").Text(name).
				Build(),
		),
		query.WithIdempotent(),
	)
	if errors.Is(err, query.ErrNoRows) {
		return store.Pack{}, store.ErrPackNotFound
	}
	if err != nil {
		return store.Pack{}, err
	}
	if err := row.ScanNamed(
		query.Named("pack_name", &pack.Name),
		query.Named("pack_exists", &pack.Exists),
		query.Named("title", &pack.Title),
		query.Named("sticker_type", &pack.StickerType),
		query.Named("raw_json", &pack.RawJSON),
		query.Named("last_attempt_at", &pack.LastAttemptAt),
		query.Named("fetched_at", &pack.FetchedAt),
	); err != nil {
		return store.Pack{}, err
	}
	if !pack.Exists {
		pack.FetchedAt = time.Time{}
	}
	return pack, nil
}

func (s *Store) SavePackMissing(ctx context.Context, name string, attemptedAt time.Time) error {
	return s.db.Query().DoTx(ctx, func(ctx context.Context, tx query.TxActor) error {
		if err := tx.Exec(ctx, `
DECLARE $pack_name AS Text;
DECLARE $last_attempt_at AS Timestamp;

UPSERT INTO sticker_packs (
	pack_name, pack_exists, title, sticker_type, raw_json, last_attempt_at, fetched_at
) VALUES (
	$pack_name, false, "", "", "", $last_attempt_at, $last_attempt_at
);`, query.WithParameters(
			ydbsdk.ParamsBuilder().
				Param("$pack_name").Text(name).
				Param("$last_attempt_at").Timestamp(attemptedAt).
				Build(),
		)); err != nil {
			return err
		}
		return tx.Exec(ctx, `
DECLARE $pack_name AS Text;

DELETE FROM stickers WHERE pack_name = $pack_name;`, query.WithParameters(
			ydbsdk.ParamsBuilder().
				Param("$pack_name").Text(name).
				Build(),
		))
	})
}

func (s *Store) SavePackWithStickers(ctx context.Context, pack store.Pack, stickers []store.Sticker) error {
	return s.db.Query().DoTx(ctx, func(ctx context.Context, tx query.TxActor) error {
		if err := tx.Exec(ctx, `
DECLARE $pack_name AS Text;
DECLARE $pack_exists AS Bool;
DECLARE $title AS Text;
DECLARE $sticker_type AS Text;
DECLARE $raw_json AS Bytes;
DECLARE $last_attempt_at AS Timestamp;
DECLARE $fetched_at AS Timestamp;

UPSERT INTO sticker_packs (
	pack_name, pack_exists, title, sticker_type, raw_json, last_attempt_at, fetched_at
) VALUES (
	$pack_name, $pack_exists, $title, $sticker_type, $raw_json, $last_attempt_at, $fetched_at
);`, query.WithParameters(
			ydbsdk.ParamsBuilder().
				Param("$pack_name").Text(pack.Name).
				Param("$pack_exists").Bool(pack.Exists).
				Param("$title").Text(pack.Title).
				Param("$sticker_type").Text(pack.StickerType).
				Param("$raw_json").Bytes(bytesOrEmpty(pack.RawJSON)).
				Param("$last_attempt_at").Timestamp(pack.LastAttemptAt).
				Param("$fetched_at").Timestamp(pack.FetchedAt).
				Build(),
		)); err != nil {
			return err
		}
		if err := tx.Exec(ctx, `
DECLARE $pack_name AS Text;

DELETE FROM stickers WHERE pack_name = $pack_name;`, query.WithParameters(
			ydbsdk.ParamsBuilder().
				Param("$pack_name").Text(pack.Name).
				Build(),
		)); err != nil {
			return err
		}
		for _, sticker := range stickers {
			if err := tx.Exec(ctx, `
DECLARE $pack_name AS Text;
DECLARE $sticker_id AS Text;
DECLARE $file_id AS Text;
DECLARE $emoji AS Text;
DECLARE $file_blob AS Bytes;
DECLARE $file_mime AS Text;
DECLARE $thumbnail_blob AS Bytes;
DECLARE $thumbnail_mime AS Text;
DECLARE $raw_json AS Bytes;

UPSERT INTO stickers (
	pack_name, sticker_id, file_id, emoji, file_blob, file_mime, thumbnail_blob, thumbnail_mime, raw_json
) VALUES (
	$pack_name, $sticker_id, $file_id, $emoji, $file_blob, $file_mime, $thumbnail_blob, $thumbnail_mime, $raw_json
);`, query.WithParameters(
				ydbsdk.ParamsBuilder().
					Param("$pack_name").Text(sticker.PackName).
					Param("$sticker_id").Text(sticker.ID).
					Param("$file_id").Text(sticker.FileID).
					Param("$emoji").Text(sticker.Emoji).
					Param("$file_blob").Bytes(bytesOrEmpty(sticker.FileBlob)).
					Param("$file_mime").Text(sticker.FileMime).
					Param("$thumbnail_blob").Bytes(bytesOrEmpty(sticker.ThumbnailBlob)).
					Param("$thumbnail_mime").Text(sticker.ThumbnailMime).
					Param("$raw_json").Bytes(bytesOrEmpty(sticker.RawJSON)).
					Build(),
			)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) GetSticker(ctx context.Context, packName, stickerID string) (store.Sticker, error) {
	var sticker store.Sticker
	row, err := s.db.Query().QueryRow(ctx, `
DECLARE $pack_name AS Text;
DECLARE $sticker_id AS Text;

SELECT pack_name, sticker_id, file_id, emoji, file_blob, file_mime, thumbnail_blob, thumbnail_mime, raw_json
FROM stickers
WHERE pack_name = $pack_name AND sticker_id = $sticker_id;`,
		query.WithParameters(
			ydbsdk.ParamsBuilder().
				Param("$pack_name").Text(packName).
				Param("$sticker_id").Text(stickerID).
				Build(),
		),
		query.WithIdempotent(),
	)
	if errors.Is(err, query.ErrNoRows) {
		return store.Sticker{}, store.ErrStickerNotFound
	}
	if err != nil {
		return store.Sticker{}, err
	}
	if err := row.ScanNamed(
		query.Named("pack_name", &sticker.PackName),
		query.Named("sticker_id", &sticker.ID),
		query.Named("file_id", &sticker.FileID),
		query.Named("emoji", &sticker.Emoji),
		query.Named("file_blob", &sticker.FileBlob),
		query.Named("file_mime", &sticker.FileMime),
		query.Named("thumbnail_blob", &sticker.ThumbnailBlob),
		query.Named("thumbnail_mime", &sticker.ThumbnailMime),
		query.Named("raw_json", &sticker.RawJSON),
	); err != nil {
		return store.Sticker{}, err
	}
	return sticker, nil
}

func (s *Store) ListStickers(ctx context.Context, packName string) ([]store.Sticker, error) {
	resultSet, err := s.db.Query().QueryResultSet(ctx, `
DECLARE $pack_name AS Text;

SELECT pack_name, sticker_id, file_id, emoji, file_mime, thumbnail_mime, raw_json
FROM stickers
WHERE pack_name = $pack_name
ORDER BY sticker_id;`,
		query.WithParameters(
			ydbsdk.ParamsBuilder().
				Param("$pack_name").Text(packName).
				Build(),
		),
		query.WithIdempotent(),
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resultSet.Close(ctx) }()

	var stickers []store.Sticker
	for row, err := range resultSet.Rows(ctx) {
		if err != nil {
			return nil, err
		}
		var sticker store.Sticker
		if err := row.ScanNamed(
			query.Named("pack_name", &sticker.PackName),
			query.Named("sticker_id", &sticker.ID),
			query.Named("file_id", &sticker.FileID),
			query.Named("emoji", &sticker.Emoji),
			query.Named("file_mime", &sticker.FileMime),
			query.Named("thumbnail_mime", &sticker.ThumbnailMime),
			query.Named("raw_json", &sticker.RawJSON),
		); err != nil {
			return nil, err
		}
		stickers = append(stickers, sticker)
	}
	return stickers, nil
}

func bytesOrEmpty(value []byte) []byte {
	if value == nil {
		return []byte{}
	}
	return value
}
