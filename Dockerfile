FROM node:20-bookworm AS webbuild
WORKDIR /web
COPY web/package.json web/package-lock.json* ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/trace ./cmd/trace \
  && address="$(go tool nm /out/trace | awk '$3 == "main.main" { address = $1; found = 1 } END { if (!found) exit 1; print address }')" \
  && printf '0x%s\n' "$address" | go tool addr2line /out/trace \
    | grep -Eq 'cmd/trace/main\.go:[1-9][0-9]*'

FROM debian:bookworm-slim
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
