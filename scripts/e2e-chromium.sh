#!/usr/bin/env bash
# Playwright Chromium'unu kurar. İndirme arada bir takılıyor ve işi süresi
# dolana kadar bekletiyor: her deneme 4 dakikada kesilir, üç kez denenir.
# e2e bağımlılıkları kurulu olmalı (npm ci).
set -euo pipefail
cd "$(dirname "$0")/../e2e"

# Kesilen deneme, sudo ile açılmış apt-get'i arkada bırakır; o da dpkg kilidini
# tutup sonraki denemeleri anında düşürür.
release_apt() {
  [ -n "${CI:-}" ] || return 0
  sudo pkill -x apt-get || true
  for _ in $(seq 1 10); do
    pgrep -x apt-get >/dev/null || break
    sleep 1
  done
  sudo pkill -9 -x apt-get || true
  sudo pkill -9 -x dpkg || true
  sudo dpkg --configure -a || true
}

for try in 1 2 3; do
  if timeout --kill-after=10 240 npx playwright install --with-deps chromium; then
    exit 0
  fi
  echo "Chromium kurulamadı (deneme ${try}/3)" >&2
  release_apt
done
exit 1
