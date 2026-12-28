# Pin the maintained Video.js 8 release and ship only static player assets.
FROM node:22-alpine AS player
WORKDIR /vendor
RUN npm pack video.js@8.24.2 --ignore-scripts && tar -xzf video.js-8.24.2.tgz \
    && mkdir /player && cp package/dist/video.min.js package/dist/video-js.min.css package/LICENSE /player/

# Ship the pinned media demuxer and small optional audio-codec workers.
RUN mkdir /audio && mkdir /vendor/mb /vendor/ac3 /vendor/dts \
    && npm pack mediabunny@1.66.8 @mediabunny/ac3@1.66.8 @mediabunny/dts@1.66.8 --ignore-scripts \
    && tar -xzf mediabunny-1.66.8.tgz -C /vendor/mb \
    && tar -xzf mediabunny-ac3-1.66.8.tgz -C /vendor/ac3 \
    && tar -xzf mediabunny-dts-1.66.8.tgz -C /vendor/dts \
    && cp /vendor/mb/package/dist/bundles/mediabunny.min.mjs /audio/ \
    && cp /vendor/mb/package/dist/bundles/mediabunny.worker.js /audio/ \
    && cp /vendor/ac3/package/dist/bundles/mediabunny-ac3.min.mjs /vendor/ac3/package/dist/bundles/mediabunny-ac3.worker.js /audio/ \
    && cp /vendor/dts/package/dist/bundles/mediabunny-dts.min.mjs /vendor/dts/package/dist/bundles/mediabunny-dts.worker.js /audio/ \
    && cp /vendor/mb/package/LICENSE /audio/LICENSE-mediabunny \
    && cp -r /vendor/ac3/package/licenses /audio/licenses-ac3 \
    && cp -r /vendor/dts/package/licenses /audio/licenses-dts \
    && cp /vendor/ac3/package/LICENSE /audio/LICENSE-ac3 \
    && cp /vendor/dts/package/LICENSE /audio/LICENSE-dts
# Movi slim ships only its standalone custom element and external WASM.
# Pin the package, exclude wrappers/extensions and cache only versioned assets.
RUN mkdir /movi /vendor/movi \
    && npm pack movi-player@0.4.1 --ignore-scripts \
    && tar -xzf movi-player-0.4.1.tgz -C /vendor/movi \
    && cp /vendor/movi/package/dist/element.slim.js /vendor/movi/package/dist/movi.wasm /vendor/movi/package/LICENSE /movi/ \
    && gzip -9 -k /movi/element.slim.js /movi/movi.wasm
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-w -s" -o /stark-cloud ./cmd/fsb
FROM alpine:3.22
RUN apk add --no-cache ca-certificates && addgroup -S stark && adduser -S -G stark stark && mkdir -p /data && chown stark:stark /data
COPY --from=build /stark-cloud /usr/local/bin/stark-cloud
COPY --from=player /player /opt/stark-player
COPY --from=player /audio /opt/stark-audio
COPY --from=player /movi /opt/stark-movi
COPY checks/movi-dolby-test.mkv /opt/stark-movi/diagnostic.mkv
WORKDIR /data
USER stark
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/stark-cloud","run"]
