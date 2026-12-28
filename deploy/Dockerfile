FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY VERSION /src/
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.1-bookworm AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY VERSION ./
COPY cmd/ cmd/
COPY internal/ internal/
ARG TARGETARCH
ARG DOCS_REF=main
RUN bash -ec '[[ "$DOCS_REF" =~ ^(main|[a-f0-9]{40}|v[0-9]+\.[0-9]+\.[0-9]+)$ ]]' && \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -mod=readonly -trimpath -ldflags="-s -w -X stellaweft/internal/server.docsRef=$DOCS_REF" -o /out/stellaweft ./cmd/stellaweft

FROM alpine:3.25
WORKDIR /app
COPY --from=builder /out/stellaweft /usr/local/bin/stellaweft
COPY LICENSE THIRD_PARTY_NOTICES /app/
COPY --from=web /src/web/dist/ /app/web/
COPY --chmod=755 deploy/docker-entrypoint.sh /usr/local/bin/
RUN sed -i 's/\r$//' /usr/local/bin/docker-entrypoint.sh
USER 1000:1000
EXPOSE 38193
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["serve"]
