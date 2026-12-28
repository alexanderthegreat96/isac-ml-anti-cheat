# Build the stats-processor binary, then ship it on a minimal base.
#
#   stats-processor  the public Ubi-Go -> map -> score /analyze service
#
# Raw-stats scoring lives on the sidecar's /predict; there is no Go proxy.

# GO_VERSION must be >= the `go` directive in go.mod.
ARG GO_VERSION=1.25

FROM golang:${GO_VERSION}-alpine AS build

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /src

# Pin the toolchain to the image's own Go so the build is reproducible and does
# not silently download another version.
ENV GOTOOLCHAIN=local

# Dependencies first so a source change does not re-download the module graph.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Static binary for a scratch-like base; symbol table and DWARF stripped.
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
        -trimpath \
        -ldflags="-s -w -X main.version=${VERSION}" \
        -o /out/stats-processor ./cmd/stats-processor


FROM alpine:3.20

# CA certificates for HTTPS; tzdata for local-time logs.
RUN apk add --no-cache ca-certificates tzdata wget \
 && addgroup -S isac && adduser -S -G isac isac

WORKDIR /app

# API keys. A new volume mounted here inherits this ownership, which is what lets
# the unprivileged user write to it.
RUN mkdir data && chown isac:isac data

COPY --from=build /out/stats-processor /usr/local/bin/

USER isac

ENV TZ=Europe/Bucharest \
    GIN_MODE=release

CMD ["stats-processor"]
