FROM golang:1.25-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd cmd
COPY internal internal

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/sticker-bot ./cmd/server

FROM alpine:3.22

RUN adduser -D -H -u 10001 app
USER app

COPY --from=build /out/sticker-bot /sticker-bot

EXPOSE 8080
ENTRYPOINT ["/sticker-bot"]
