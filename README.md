# Kobold As A Service (Go)

A small HTTP API that conjures whimsical kobold RPG character sheets on demand. Names, origins and backstories come from [Polygen](https://github.com/alvisespano/Polygen) grammars, run by [polygen-go](https://github.com/Procionegobbo/polygen-go), a Go port of the engine.

This is a Go rewrite of [kobold-as-a-service](https://github.com/Procionegobbo/kobold-as-a-service) (Laravel), with the same public contract, built with a hexagonal (ports and adapters) architecture. See [docs/DESIGN.md](docs/DESIGN.md) for the why behind the structure.

## API

One route: `POST /generate-kobold`, with an optional JSON body.

```bash
curl -X POST http://localhost:8080/generate-kobold \
  -H "Content-Type: application/json" \
  -d '{"language": "en"}'
```

```json
{
  "KoboldName": "Kachork",
  "KoboldSurname": "De Kurolu",
  "KoboldOrigin": "The pit of Woszwoltor",
  "KoboldColor": "crystal of emerald and green",
  "SpecialTrait": "speaks with the dead",
  "KoboldKinship": "cousin on mother's side of the father of Skrudo",
  "KoboldDish": "cat and butterfly dragon hunter's style with mayonnaise",
  "KoboldStory": "the clutch of Kachork was abandoned in a place known as ...",
  "KoboldJob": "rain master"
}
```

| `language` | Result |
|---|---|
| missing, or no body | Italian |
| `it`, `en` (any case) | that language |
| any other two letters, e.g. `fr` | falls back to Italian |
| anything else (`ita`, `1t`, `""`) | `422` with `{"message": ..., "errors": {"language": [...]}}` |

The `Content-Language` response header says which language was used. A malformed body gives `400`, another method `405`, a generation failure `500` with `{"error": "..."}`. `KoboldSurname` may be empty: some kobolds have no surname.

### Rate limit and bypass

Each client IP may make 1 request per second (configurable). Excess requests get `429 Too Many Requests` with a `Retry-After` header.

Trusted callers can skip the limiter with a pre-shared secret in the `X-Bypass-Key` header:

```bash
curl -X POST http://localhost:8080/generate-kobold -H "X-Bypass-Key: your-secret-key"
```

Keys are set with the `THROTTLE_BYPASSERS` environment variable (comma separated). They are compared in constant time.

## Configuration

All settings are environment variables; see [.env.example](.env.example).

| Variable | Default | Meaning |
|---|---|---|
| `KAAS_ADDR` | `:8080` | listen address (`PORT=9000` also works) |
| `KAAS_RATE_LIMIT` | `1` | requests per second per IP |
| `KAAS_RATE_BURST` | `1` | burst size |
| `THROTTLE_BYPASSERS` | empty | comma separated bypass keys; empty disables the bypass |
| `KAAS_TRUST_PROXY` | `false` | take the client IP from the last `X-Forwarded-For` entry. Enable it only behind a reverse proxy, or anyone can pick their own IP |
| `KAAS_GRAMMAR_DIR` | empty | load `kobold_json_<lang>.grm` from this directory instead of the embedded grammars |

Adding a language is just adding `kobold_json_<lang>.grm` (embedded under `internal/adapters/polygen/grammars/`, or in `KAAS_GRAMMAR_DIR`).

## Private module setup

`polygen-go` is a private repository, so Go cannot fetch it through the public module proxy or verify it against the public checksum database. Tell Go it is private, and let git authenticate to GitHub.

```bash
# once per machine: skip proxy.golang.org and sum.golang.org for these modules
go env -w GOPRIVATE='github.com/Procionegobbo/*'

# and make git authenticate, with one of:
gh auth setup-git                                              # if you use the GitHub CLI
git config --global url."git@github.com:".insteadOf "https://github.com/"   # if you use SSH keys
```

After that `go build`, `go test` and `go mod tidy` work as usual. In CI set `GOPRIVATE` as an environment variable and give git a token, for example with `GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=url.https://x-access-token:$TOKEN@github.com/.insteadOf GIT_CONFIG_VALUE_0=https://github.com/`.

To work on both repositories at once, without pushing polygen-go first, use a workspace next to the two checkouts (`go.work` is git-ignored):

```bash
cd ..   # the folder containing polygen-go/ and kobold-as-a-service-go/
go work init ./kobold-as-a-service-go ./polygen-go
```

## Run

```bash
go run ./cmd/kaas
# or
THROTTLE_BYPASSERS=s3cret KAAS_RATE_LIMIT=2 go run ./cmd/kaas
```

Logs are JSON on stdout. `SIGTERM`/Ctrl-C shut the server down gracefully.

### Docker

```bash
GH_TOKEN=$(gh auth token) docker build --secret id=gh_token,env=GH_TOKEN -t kaas .
docker run --rm -p 8080:8080 -e THROTTLE_BYPASSERS=s3cret kaas
```

The token is a BuildKit secret: it is used to download modules and never stored in the image. The final image is distroless, runs as non-root and holds only the static binary (grammars are embedded).

## Test

```bash
go test ./...
go test -race ./...
```

## Credits

Polygen by Alvise Spanò. Inspired by the tabletop adventures and podcasts of [FumbleGDR](https://www.fumblegdr.it). Made by Federico "Procionegobbo" Maiorini.
