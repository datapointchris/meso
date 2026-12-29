# The tag names the Go release go.mod declares, which is the one CI tests.
# This image sets GOTOOLCHAIN=local and ignores go.mod's toolchain line, so
# the tag alone decides what compiles the binary.
FROM golang:1.26.12-alpine AS builder
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o meso-api . \
    && CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o meso-seed ./cmd/seed

FROM alpine:3.22
# The base tag's packages trail Alpine's security fixes until the tag is
# rebuilt, so the upgrade takes each published fix when the image is built.
# The server reads its migrations and writes nothing, so it runs as a user that
# owns neither, at a uid no other image shares.
RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates tzdata \
    && adduser -D -u 10011 meso
WORKDIR /app
COPY --from=builder /build/meso-api .
# `./meso-api migrate` migrates and writes the lookup rows. The seed one-shot
# writes the same rows alone, for a compose host's deploy that runs it after
# the stack is up: `docker compose run --rm --entrypoint ./meso-seed api`.
COPY --from=builder /build/meso-seed .
COPY --from=builder /build/migrations ./migrations
USER 10011:10011
EXPOSE 8088
CMD ["./meso-api"]
