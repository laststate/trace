# Web build stage (Node, pinned digest).
FROM node:20-bookworm@sha256:8f693eaa7e0a8e71560c9a82b55fd54c2ae920a2ba5d2cde28bac7d1c01c9ba5 AS webbuild
WORKDIR /web
COPY web/package.json web/package-lock.json* ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Go build stage (pinned digest).
FROM golang:1.26-bookworm@sha256:ea47ee45f1284d60f9cc09cb2c3bb4f508c256b640bd8bb30342ff13d1adcb52 AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/trace ./cmd/trace \
  && address="$(go tool nm /out/trace | awk '$3 == "main.main" { address = $1; found = 1 } END { if (!found) exit 1; print address }')" \
  && printf '0x%s\n' "$address" | go tool addr2line /out/trace \
    | grep -Eq 'cmd/trace/main\.go:[1-9][0-9]*'

# Runtime stage (pinned digest).
FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates binutils \
  && rm -rf /var/lib/apt/lists/* \
  && groupadd -r trace && useradd -r -g trace -d /app -s /usr/sbin/nologin trace \
  && mkdir -p /app /data/objects && chown -R trace:trace /app /data
WORKDIR /app
COPY --from=build /out/trace /app/trace
COPY --from=webbuild /web/dist /app/web/dist
RUN chown -R trace:trace /app
ENV TRACE_WEB_DIR=/app/web/dist
ENV TRACE_OBJECT_DIR=/data/objects
EXPOSE 8080
USER trace
ENTRYPOINT ["/app/trace"]
