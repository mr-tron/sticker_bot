# sticker_bot

Minimal HTTP proxy for Telegram sticker packs.

## Run

### Docker Compose


```sh
export TELEGRAM_BOT_TOKEN='123:abc'
export DB_KIND='postgres'
go run ./cmd/server
```

Optional variables:

- `TELEGRAM_RPS`, default `10`
- `LOG_LEVEL`, one of `debug`, `info`, `warn`, `error`
- `TELEGRAM_API_BASE`, default `https://api.telegram.org`
- `TELEGRAM_FILE_BASE`, default `https://api.telegram.org/file`


## HTTP API

- `GET /` returns a small self-contained HTML usage page.
- `GET /{pack_name}` fetches and caches the sticker pack metadata and sticker blobs, then returns pack metadata plus a `stickers` list.
- `GET /{pack_name}/{sticker_id}/file` returns the sticker file.
- `GET /{pack_name}/{sticker_id}/thumbnail` returns the thumbnail if Telegram provided one.

`sticker_id` is Telegram's `file_unique_id`. It is stable enough for public URLs, while `file_id` can change and is kept internally for Telegram API calls.

On startup the service creates the required tables if they do not exist. If Telegram says a pack does not exist, that negative result is stored and later requests for the same pack do not call Telegram again.
