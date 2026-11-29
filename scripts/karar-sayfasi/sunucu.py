#!/usr/bin/env python3
"""Rakip karşılaştırma ve karar sayfası için yerel sunucu (#947).

Kullanım (repo kökünden):

    make karar-sayfasi
    # ya da
    python3 scripts/karar-sayfasi/sunucu.py

Yalnız 127.0.0.1'de, boş bir kapıda dinler ve sayfayı varsayılan tarayıcıda
açar. Bağımlılık yok (yalnız Python standart kütüphanesi).

Sayfa verisi docs/arastirma/rakip-uzantilar.json, hukuk taslağı
docs/hukuk/captcha-acik-riza-taslak.md dosyasından gelir.

"Kararlarımı gönder":
  - kararları docs/arastirma/kararlar/rakip-uzantilar-<tarih>.json dosyasına
    yazar (dosya adı sunucuda üretilir; istemci yol veremez),
  - Markdown özeti `gh issue comment 947` ile issue'ya ekler. gh yoksa ya da
    hata verirse sayfa "Özeti kopyala" ve "Dosya olarak indir" yedeklerini
    gösterir.

Test seçenekleri:
  --tarayici-acma      tarayıcıyı açma
  --yorum-yok          gh ile yorum gönderme (CI testi bunu kullanır)
  --kararlar-dizini D  karar dosyalarını D'ye yaz (yalnız komut satırından)
"""

from __future__ import annotations

import argparse
import datetime as _dt
import http.server
import json
import re
import secrets
import shutil
import subprocess
import sys
import threading
import webbrowser
from pathlib import Path
from typing import Any

BURASI = Path(__file__).resolve().parent
KOK = BURASI.parents[1]
VERI = KOK / "docs" / "arastirma" / "rakip-uzantilar.json"
TASLAK = KOK / "docs" / "hukuk" / "captcha-acik-riza-taslak.md"
VARSAYILAN_KARAR_DIZINI = KOK / "docs" / "arastirma" / "kararlar"
ASSETS = BURASI / "assets"

REPO = "HakanAplikasyonu/hakan-app-go"
ISSUE = "947"

STATIK = {
    "/": ("index.html", "text/html; charset=utf-8"),
    "/index.html": ("index.html", "text/html; charset=utf-8"),
    "/stil.css": ("stil.css", "text/css; charset=utf-8"),
    "/uygulama.js": ("uygulama.js", "text/javascript; charset=utf-8"),
}
LOGO_ADI = re.compile(r"^/assets/([a-z0-9-]{1,40})\.png$")

AZAMI_GOVDE = 256 * 1024
KART_SECIMLERI = {"simdi", "sonra", "hayir", "gorusme"}
CAPTCHA_SECIMLERI = {"a", "b", "c", "d"}
CAPTCHA_PORTALLARI = {"sgk", "gib"}
KART_ID = re.compile(r"^[a-z0-9-]{1,40}$")


class SemaHatasi(ValueError):
    """Gönderilen kararlar beklenen biçimde değil."""


def kart_kimlikleri(veri: dict[str, Any]) -> set[str]:
    return {k["id"] for k in veri["kararlar"]["kartlar"]}


def _metin(deger: Any, ad: str, azami: int) -> str:
    if deger is None:
        return ""
    if not isinstance(deger, str):
        raise SemaHatasi(f"{ad} metin olmalı")
    if len(deger) > azami:
        raise SemaHatasi(f"{ad} çok uzun")
    if "\x00" in deger:
        raise SemaHatasi(f"{ad} geçersiz karakter içeriyor")
    return deger


def dogrula(govde: Any, kimlikler: set[str]) -> dict[str, Any]:
    """Gönderilen kararları denetler ve yalnız bilinen alanlarla yeni bir sözlük döner."""
    if not isinstance(govde, dict):
        raise SemaHatasi("gövde bir nesne olmalı")
    izinli = {"surum", "kartlar", "sira", "captcha", "genelNot", "ozet"}
    fazla = set(govde) - izinli
    if fazla:
        raise SemaHatasi("bilinmeyen alan: " + ", ".join(sorted(fazla)))
    if govde.get("surum") != 1:
        raise SemaHatasi("surum 1 olmalı")

    kartlar_girdi = govde.get("kartlar")
    if not isinstance(kartlar_girdi, dict):
        raise SemaHatasi("kartlar bir nesne olmalı")
    kartlar: dict[str, dict[str, str | None]] = {}
    for kid, deger in kartlar_girdi.items():
        if not isinstance(kid, str) or not KART_ID.match(kid) or kid not in kimlikler:
            raise SemaHatasi("bilinmeyen kart")
        if not isinstance(deger, dict) or set(deger) - {"secim", "not"}:
            raise SemaHatasi("kart biçimi yanlış")
        secim = deger.get("secim")
        if secim is not None and secim not in KART_SECIMLERI:
            raise SemaHatasi("kart seçimi yanlış")
        kartlar[kid] = {"secim": secim, "not": _metin(deger.get("not"), "not", 2000)}

    sira_girdi = govde.get("sira", [])
    if not isinstance(sira_girdi, list) or len(sira_girdi) > len(kimlikler):
        raise SemaHatasi("sira bir liste olmalı")
    sira: list[str] = []
    for kid in sira_girdi:
        if not isinstance(kid, str) or kid not in kimlikler or kid in sira:
            raise SemaHatasi("sira yanlış")
        sira.append(kid)

    c = govde.get("captcha")
    if not isinstance(c, dict) or set(c) - {"secim", "portal", "not"}:
        raise SemaHatasi("captcha biçimi yanlış")
    c_secim = c.get("secim")
    if c_secim is not None and c_secim not in CAPTCHA_SECIMLERI:
        raise SemaHatasi("captcha seçimi yanlış")
    c_portal = c.get("portal")
    if c_portal is not None and c_portal not in CAPTCHA_PORTALLARI:
        raise SemaHatasi("captcha portalı yanlış")
    captcha = {"secim": c_secim, "portal": c_portal, "not": _metin(c.get("not"), "captcha notu", 4000)}

    ozet = _metin(govde.get("ozet"), "ozet", 60000)
    if not ozet.strip():
        raise SemaHatasi("ozet boş olamaz")

    return {
        "surum": 1,
        "kartlar": kartlar,
        "sira": sira,
        "captcha": captcha,
        "genelNot": _metin(govde.get("genelNot"), "genel not", 4000),
        "ozet": ozet,
    }


def karar_dosyasi_yaz(dizin: Path, kayit: dict[str, Any], bugun: _dt.date | None = None) -> Path:
    """Kaydı dizin/rakip-uzantilar-<tarih>[-n].json olarak yazar; var olanın üstüne yazmaz."""
    bugun = bugun or _dt.date.today()
    dizin.mkdir(parents=True, exist_ok=True)
    taban = f"rakip-uzantilar-{bugun.isoformat()}"
    for n in range(1, 1000):
        ad = f"{taban}.json" if n == 1 else f"{taban}-{n}.json"
        yol = dizin / ad
        try:
            with open(yol, "x", encoding="utf-8") as f:
                json.dump(kayit, f, ensure_ascii=False, indent=2)
                f.write("\n")
            return yol
        except FileExistsError:
            continue
    raise RuntimeError("karar dosyası için ad bulunamadı")


def yorum_gonder(ozet: str) -> dict[str, str]:
    gh = shutil.which("gh")
    if not gh:
        return {"durum": "hata", "mesaj": "Bu bilgisayarda GitHub komut aracı (gh) bulunamadı."}
    try:
        sonuc = subprocess.run(
            [gh, "issue", "comment", ISSUE, "-R", REPO, "--body-file", "-"],
            input=ozet,
            capture_output=True,
            text=True,
            timeout=60,
            check=False,
        )
    except (OSError, subprocess.SubprocessError) as hata:
        return {"durum": "hata", "mesaj": f"Yorum gönderilemedi: {type(hata).__name__}"}
    if sonuc.returncode != 0:
        satir = (sonuc.stderr or "").strip().splitlines()
        return {"durum": "hata", "mesaj": "Yorum gönderilemedi: " + (satir[-1][:200] if satir else "bilinmeyen hata")}
    baglanti = ""
    for s in (sonuc.stdout or "").split():
        if s.startswith("https://github.com/"):
            baglanti = s
    return {"durum": "gonderildi", "mesaj": "Özet issue'ya yorum olarak eklendi.", "baglanti": baglanti}


class Isleyici(http.server.BaseHTTPRequestHandler):
    server_version = "KararSayfasi/1"
    sys_version = ""

    # Sunucu ayarları (ana() içinde atanır).
    oturum = ""
    yorum_yok = False
    karar_dizini = VARSAYILAN_KARAR_DIZINI
    kilit = threading.Lock()

    def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
        sys.stderr.write("karar-sayfasi: " + (format % args) + "\n")

    def _basliklar(self, tur: str, uzunluk: int) -> None:
        self.send_header("Content-Type", tur)
        self.send_header("Content-Length", str(uzunluk))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.send_header("Referrer-Policy", "no-referrer")
        self.send_header("X-Frame-Options", "DENY")
        self.send_header(
            "Content-Security-Policy",
            "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; "
            "connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
        )

    def _gonder(self, kod: int, tur: str, govde: bytes) -> None:
        self.send_response(kod)
        self._basliklar(tur, len(govde))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(govde)

    def _json(self, kod: int, nesne: Any) -> None:
        self._gonder(kod, "application/json; charset=utf-8", json.dumps(nesne, ensure_ascii=False).encode("utf-8"))

    def _host_dogru(self) -> bool:
        beklenen = f"127.0.0.1:{self.server.server_address[1]}"
        return self.headers.get("Host", "") == beklenen

    def do_HEAD(self) -> None:  # noqa: N802
        self.do_GET()

    def do_GET(self) -> None:  # noqa: N802
        if not self._host_dogru():
            self._json(421, {"hata": "yanlış adres"})
            return
        yol = self.path.split("?", 1)[0]
        if yol in STATIK:
            ad, tur = STATIK[yol]
            govde = (BURASI / ad).read_bytes()
            if ad == "index.html":
                govde = govde.replace(b"__KARAR_OTURUM__", self.oturum.encode("ascii"))
            self._gonder(200, tur, govde)
            return
        if yol == "/veri.json":
            self._gonder(200, "application/json; charset=utf-8", VERI.read_bytes())
            return
        if yol == "/taslak.md":
            self._gonder(200, "text/plain; charset=utf-8", TASLAK.read_bytes())
            return
        m = LOGO_ADI.match(yol)
        if m:
            dosya = ASSETS / f"{m.group(1)}.png"
            if dosya.is_file() and dosya.resolve().parent == ASSETS.resolve():
                self._gonder(200, "image/png", dosya.read_bytes())
                return
        self._json(404, {"hata": "bulunamadı"})

    def do_POST(self) -> None:  # noqa: N802
        if self.path != "/api/kararlar":
            self._json(404, {"hata": "bulunamadı"})
            return
        if not self._host_dogru():
            self._json(421, {"hata": "yanlış adres"})
            return
        koken = self.headers.get("Origin")
        if koken is not None and koken != f"http://127.0.0.1:{self.server.server_address[1]}":
            self._json(403, {"hata": "izin yok"})
            return
        if not secrets.compare_digest(self.headers.get("X-Karar-Oturum", ""), self.oturum):
            self._json(403, {"hata": "izin yok"})
            return
        if (self.headers.get("Content-Type", "").split(";")[0].strip().lower()) != "application/json":
            self._json(415, {"hata": "yalnız JSON"})
            return
        try:
            uzunluk = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            uzunluk = -1
        if uzunluk <= 0 or uzunluk > AZAMI_GOVDE:
            self._json(413, {"hata": "gövde boyu uygun değil"})
            return
        try:
            govde = json.loads(self.rfile.read(uzunluk).decode("utf-8"))
            veri = json.loads(VERI.read_text(encoding="utf-8"))
            temiz = dogrula(govde, kart_kimlikleri(veri))
        except (UnicodeDecodeError, json.JSONDecodeError):
            self._json(400, {"hata": "JSON okunamadı"})
            return
        except SemaHatasi as hata:
            self._json(400, {"hata": str(hata)})
            return

        kayit = {
            "issue": int(ISSUE),
            "olusturma": _dt.datetime.now().astimezone().isoformat(timespec="seconds"),
            "veriTarihi": veri.get("tarih"),
            **temiz,
        }
        with self.kilit:
            yol = karar_dosyasi_yaz(self.karar_dizini, kayit)
        try:
            goreli = str(yol.relative_to(KOK))
        except ValueError:
            goreli = str(yol)
        if self.yorum_yok:
            yorum = {"durum": "atlandi", "mesaj": "Yorum gönderimi bu çalıştırmada kapalı."}
        else:
            yorum = yorum_gonder(temiz["ozet"])
        self._json(200, {"dosya": goreli, "yorum": yorum})


def ana(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description="Rakip karşılaştırma ve karar sayfası (#947)")
    ap.add_argument("--port", type=int, default=0, help="kapı (0: boş bir kapı seçilir)")
    ap.add_argument("--tarayici-acma", action="store_true", help="tarayıcıyı açma")
    ap.add_argument("--yorum-yok", action="store_true", help="gh ile issue yorumu gönderme")
    ap.add_argument("--kararlar-dizini", type=Path, default=None, help="karar dosyalarının yazılacağı dizin")
    args = ap.parse_args(argv)

    Isleyici.oturum = secrets.token_urlsafe(24)
    Isleyici.yorum_yok = args.yorum_yok
    if args.kararlar_dizini is not None:
        Isleyici.karar_dizini = args.kararlar_dizini.resolve()

    sunucu = http.server.ThreadingHTTPServer(("127.0.0.1", args.port), Isleyici)
    adres = f"http://127.0.0.1:{sunucu.server_address[1]}/"
    print(f"KARAR_SAYFASI_URL={adres}", flush=True)
    print("Karar sayfası açıldı. Kapatmak için bu pencerede Ctrl+C'ye basın.", flush=True)
    if not args.tarayici_acma:
        threading.Timer(0.3, lambda: webbrowser.open(adres)).start()
    try:
        sunucu.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        sunucu.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(ana())
