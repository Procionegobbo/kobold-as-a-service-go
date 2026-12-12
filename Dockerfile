# syntax=docker/dockerfile:1

# ---- build ----
FROM golang:1.24-alpine AS build
RUN apk add --no-cache git
WORKDIR /src

# polygen-go is a private module: Go must skip the public proxy and checksum
# database for it, and git needs a token to clone it. The token is passed as
# a BuildKit secret, so it never ends up in an image layer:
#   docker build --secret id=gh_token,env=GH_TOKEN -t kaas .
ENV GOPRIVATE=github.com/Procionegobbo/*
COPY go.mod go.sum ./
# GIT_CONFIG_* variables configure git for this command only, so the
# token is not written to any file either.
RUN --mount=type=secret,id=gh_token \
    GIT_CONFIG_COUNT=1 \
    GIT_CONFIG_KEY_0="url.https://x-access-token:$(cat /run/secrets/gh_token)@github.com/.insteadOf" \
    GIT_CONFIG_VALUE_0="https://github.com/" \
    go mod download

COPY . .
# CGO off gives a static binary that runs on an empty image.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /kaas ./cmd/kaas

# ---- run ----
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /kaas /kaas
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/kaas"]
