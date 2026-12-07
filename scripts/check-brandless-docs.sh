#!/usr/bin/env bash
# Dışarıya olduğu gibi iletilen belgelerde ürün ve alan adımız geçmez.
# Dosya adı ve yolu istisna değildir; içerik denetlenir.
set -euo pipefail

cd "$(dirname "$0")/.."

files=(
  docs/kaynak/easytrade-oauth-ihtiyac-listesi.md
)

bad=0
for f in "${files[@]}"; do
  if [[ ! -f "$f" ]]; then
    echo "eksik: $f" >&2
    bad=1
    continue
  fi
  if grep -niE 'hakan|crmeasytradetr|portal' "$f"; then
    echo "markasız olmalı: $f" >&2
    bad=1
  fi
done
exit "$bad"
