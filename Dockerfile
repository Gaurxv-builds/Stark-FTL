FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-w -s" -o /stark-cloud ./cmd/fsb
FROM alpine:3.22
RUN apk add --no-cache ca-certificates && addgroup -S stark && adduser -S -G stark stark && mkdir -p /data && chown stark:stark /data
COPY --from=build /stark-cloud /usr/local/bin/stark-cloud
WORKDIR /data
USER stark
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/stark-cloud","run"]
