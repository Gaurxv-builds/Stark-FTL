# Pin the maintained Video.js 8 release and ship only static player assets.
FROM node:22-alpine AS player
WORKDIR /vendor
RUN npm pack video.js@8.24.2 --ignore-scripts && tar -xzf video.js-8.24.2.tgz \
    && mkdir /player && cp package/dist/video.min.js package/dist/video-js.min.css package/LICENSE /player/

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
WORKDIR /data
USER stark
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/stark-cloud","run"]
