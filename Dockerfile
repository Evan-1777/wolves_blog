# syntax=docker/dockerfile:1

FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN NODE_OPTIONS="--max-old-space-size=2048" npm ci --no-audit --no-fund
COPY web/ ./
RUN NODE_OPTIONS="--max-old-space-size=2048" npm run build

FROM golang:1.27-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist-public ./web/dist-public
COPY --from=web-builder /src/web/dist-admin ./web/dist-admin
RUN CGO_ENABLED=0 GOMAXPROCS=2 go build -trimpath -ldflags="-s -w" -o /out/wolves_blog ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates \
  && addgroup -S wolves \
  && adduser -S -G wolves -u 10001 wolves \
  && mkdir -p /data \
  && chown -R wolves:wolves /data
COPY --from=go-builder /out/wolves_blog /usr/local/bin/wolves_blog
USER wolves
VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/wolves_blog"]
