# syntax=docker/dockerfile:1

# ---- build ----
FROM golang:1.26-alpine AS build
WORKDIR /src

# Download modules first, in their own layer: it is rebuilt only when
# go.mod or go.sum change, not at every code change.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO off gives a static binary that runs on an empty image.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /kaas ./cmd/kaas

# ---- run ----
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /kaas /kaas
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/kaas"]
