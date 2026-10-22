FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
COPY vendor/ ./vendor/
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -o server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -mod=vendor -o admin-recover ./cmd/admin-recover

RUN ARCH=$(uname -m) && \
    if [ "$ARCH" = "aarch64" ]; then ARCH="arm64"; else ARCH="amd64"; fi && \
    wget -q "https://github.com/golang-migrate/migrate/releases/download/v4.17.0/migrate.linux-${ARCH}.tar.gz" -O /tmp/migrate.tar.gz && \
    tar -xzf /tmp/migrate.tar.gz -C /usr/local/bin && \
    chmod +x /usr/local/bin/migrate

FROM alpine:3.19
# antiword reads .doc resumes; poppler-utils is pdftotext (the main PDF text engine) and pdftoppm (renders scanned
# PDFs for the optional vision model); poppler-data is what pdftotext needs for the Chinese PDFs whose fonts are
# not embedded. Keep the same list in Dockerfile.test-tools, which the converter tests run in.
RUN apk --no-cache add ca-certificates tzdata curl antiword poppler-utils poppler-data
WORKDIR /app
COPY --from=builder /app/server .
COPY --from=builder /app/admin-recover .
COPY --from=builder /usr/local/bin/migrate /usr/local/bin/migrate
COPY migrations/ ./migrations/
COPY entrypoint.sh .
RUN chmod +x entrypoint.sh
EXPOSE 8080
ENTRYPOINT ["./entrypoint.sh"]
