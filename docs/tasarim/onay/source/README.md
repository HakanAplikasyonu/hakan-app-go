# Onay taslağının kaynağı

`../HAKAN-Masaustu-ve-Luca-Gecmis-Taslak.pdf` bu klasörden üretilir. Ekranlar masaüstü arayüzünün gerçek bileşenleriyle, uydurma veriyle çizilir. Buradaki hiçbir dosya uygulamaya girmez ve bu dal main'e birleştirilmez.

```sh
(cd desktop/ui-react && npm ci) && (cd e2e && npm ci && npx playwright install chromium)
cd docs/tasarim/onay/source
ln -s ../../../../desktop/ui-react/node_modules node_modules
npx vite --config vite.config.mjs &   # 127.0.0.1:1431
node capture.mjs                          # ekranlar -> images/
node document.mjs                        # PDF; taşan sayfayı yazar
```

| Dosya | İçerik |
|---|---|
| `screens/fake.ts` | Bugünkü ekranlar için uydurma ofis |
| `screens/drafts.tsx` | Öneri ekranları |
| `document.mjs`, `document.css` | Belgenin metni ve görünümü |
