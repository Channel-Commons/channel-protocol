# Build from the reference directory: docker build -f deploy/Dockerfile .
FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/channel-network ./cmd/channel-service \
 && mkdir -p /out/state

FROM alpine:3.23
RUN apk add --no-cache ca-certificates ffmpeg && adduser -D -u 10001 channel
COPY --from=build /out/channel-network /out/channel-service /usr/local/bin/
COPY --from=build --chown=channel:channel /out/state /state
COPY deploy/jarvis.json /etc/channel/jarvis.json
USER channel
VOLUME /state
