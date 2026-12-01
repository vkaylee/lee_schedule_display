FROM oven/bun:1.4.5 AS bun
FROM golang:1.26.11-bookworm
COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
RUN go install github.com/air-verse/air@v1.67.4 \
 && go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
WORKDIR /workspace
