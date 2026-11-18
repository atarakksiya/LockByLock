FROM golang:1.26-bookworm AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -trimpath -o /out/lockbylock ./cmd/lockbylock

FROM alpine:3.23

RUN mkdir -m 0700 /data && chown 10001:10001 /data
COPY --from=build /out/lockbylock /usr/local/bin/lockbylock
ENV LOCKBYLOCK_ADDR=0.0.0.0:8080 \
    LOCKBYLOCK_DB=/data/lockbylock.sqlite

USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/lockbylock"]
