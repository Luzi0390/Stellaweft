FROM golang:1.27.1-bookworm AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go schema.sql VERSION ./
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /out/stellaweft .

FROM alpine:3.25
WORKDIR /app
COPY --from=builder /out/stellaweft /usr/local/bin/stellaweft
COPY LICENSE THIRD_PARTY_NOTICES /app/
COPY --chmod=755 docker-entrypoint.sh /usr/local/bin/
RUN sed -i 's/\r$//' /usr/local/bin/docker-entrypoint.sh
USER 1000:1000
EXPOSE 38193
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["serve"]
