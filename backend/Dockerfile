# syntax=docker/dockerfile:1

FROM golang:1.26.12-alpine AS builder

WORKDIR /src

RUN apk add --no-cache ca-certificates git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Release provenance (set by CI; local builds keep the defaults -> "dev").
# RELEASE_JSON_B64 is base64 so multi-line notes survive as one build arg; it
# replaces the `{}` placeholder that internal/buildinfo embeds via go:embed.
# Declared after `go mod download` so the module cache layer stays warm.
ARG VERSION=
ARG GIT_SHA=
ARG BUILD_TIME=
ARG RELEASE_JSON_B64=

RUN if [ -n "${RELEASE_JSON_B64}" ]; then \
      printf '%s' "${RELEASE_JSON_B64}" | base64 -d > internal/buildinfo/release.json; \
    fi && \
    BI=github.com/HakanAplikasyonu/hakan-app-go/backend/internal/buildinfo && \
    LDFLAGS="-s -w -X ${BI}.Version=${VERSION} -X ${BI}.GitSHA=${GIT_SHA} -X ${BI}.BuildTime=${BUILD_TIME}" && \
    for cmd in server worker release-record create-super-admin secrets-rotate field-crypt egress-check; do \
      CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
      go build -trimpath -ldflags="${LDFLAGS}" -o "/out/${cmd}" "./cmd/${cmd}" || exit 1; \
    done

FROM migrate/migrate:v4.20.1 AS migrate

FROM alpine:3.24 AS runtime

# tesseract: OCR pre-pass that blacks out personal data in receipt photos
# before they go to the AI provider (AI_IMAGE_REDACTION, issue #169).
# poppler-utils: pdftoppm turns scanned bank statement PDFs into page
# images (first 5 pages, 150 DPI, 30 s; issue #780). About +10 MB.
RUN apk add --no-cache ca-certificates tzdata tesseract-ocr tesseract-ocr-data-tur poppler-utils \
    && adduser -D -H -u 10001 appuser

WORKDIR /app

COPY --from=migrate /usr/local/bin/migrate /usr/local/bin/migrate
COPY --from=builder /out/server /app/server
COPY --from=builder /out/worker /app/worker
COPY --from=builder /out/release-record /app/release-record
COPY --from=builder /out/create-super-admin /app/create-super-admin
COPY --from=builder /out/secrets-rotate /app/secrets-rotate
COPY --from=builder /out/field-crypt /app/field-crypt
COPY --from=builder /out/egress-check /app/egress-check
COPY migrations /app/migrations
COPY deploy/docker/entrypoint.sh /app/entrypoint.sh

RUN chmod +x /app/entrypoint.sh \
    && chown -R appuser:appuser /app

USER appuser

EXPOSE 8080

ENV APP_HTTP_ADDR=:8080
ENV APP_ROLE=server
ENV AUTO_MIGRATE=true

ENTRYPOINT ["/app/entrypoint.sh"]
