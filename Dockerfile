FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /nunno .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && adduser -D -H -u 10001 nunno && mkdir /data && chown 10001:10001 /data
COPY --from=build /nunno /usr/local/bin/nunno
USER 10001:10001
ENV APP_PORT=8080 DATABASE_PATH=/data/nunno.db GOMEMLIMIT=320MiB
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=4s --start-period=15s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1:${APP_PORT}/readyz || exit 1
ENTRYPOINT ["/usr/local/bin/nunno"]
