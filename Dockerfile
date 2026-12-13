FROM node:24-alpine AS web-builder
WORKDIR /src/cmd/ratiowatch/web
RUN corepack enable && corepack prepare pnpm@10.33.0 --activate
COPY cmd/ratiowatch/web/package.json cmd/ratiowatch/web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY cmd/ratiowatch/web/ ./
RUN pnpm build

FROM golang:1.27-alpine AS go-builder
WORKDIR /src
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web-builder /src/cmd/ratiowatch/web/dist ./cmd/ratiowatch/web/dist
RUN CGO_ENABLED=0 go build -trimpath \
	-ldflags "-s -w -X main.buildVersion=${VERSION} -X main.buildCommit=${COMMIT} -X main.buildDate=${BUILD_DATE}" \
	-o /out/ratiowatch ./cmd/ratiowatch

FROM alpine:3.21 AS runtime
RUN apk add --no-cache ca-certificates tzdata wget \
	&& addgroup -S ratiowatch \
	&& adduser -S -G ratiowatch -h /app -s /sbin/nologin ratiowatch
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=go-builder /out/ratiowatch /app/ratiowatch
COPY deploy/config.docker.yaml /app/config.yaml
RUN chown -R ratiowatch:ratiowatch /app
USER ratiowatch
EXPOSE 8800
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
	CMD wget -q -O /dev/null http://127.0.0.1:8800/api/health || exit 1
ENTRYPOINT ["/app/ratiowatch"]
CMD ["-f", "/app/config.yaml"]
