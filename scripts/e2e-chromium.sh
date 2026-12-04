#!/usr/bin/env bash
# Playwright Chromium'unu kurar. İndirme arada bir takılıyor ve işi süresi
# dolana kadar bekletiyor: her deneme 4 dakikada kesilir, üç kez denenir.
# e2e bağımlılıkları kurulu olmalı (npm ci).
set -euo pipefail
cd "$(dirname "$0")/../e2e"
for try in 1 2 3; do
  if timeout --kill-after=10 240 npx playwright install --with-deps chromium; then
    exit 0
  fi
  echo "Chromium kurulamadı (deneme ${try}/3)" >&2
done
exit 1
