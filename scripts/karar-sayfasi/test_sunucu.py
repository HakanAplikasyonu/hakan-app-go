"""Karar sayfası sunucusunun birim testleri (#947). CI: karar-sayfasi iş akışı."""

from __future__ import annotations

import datetime as dt
import json
import tempfile
import unittest
from pathlib import Path

import sunucu

KIMLIKLER = {"k938", "k958", "x-port"}


def gecerli(**ek):
    govde = {
        "surum": 1,
        "kartlar": {"k938": {"secim": "simdi", "not": "önce bu"}, "k958": {"secim": "simdi"}, "x-port": {"secim": "hayir", "not": ""}},
        "sira": ["k958", "k938"],
        "captcha": {"secim": "b", "portal": "gib", "not": ""},
        "genelNot": "",
        "ozet": "## Kararlar\n- k938: şimdi",
    }
    govde.update(ek)
    return govde


class DogrulaTesti(unittest.TestCase):
    def test_gecerli_govde(self):
        temiz = sunucu.dogrula(gecerli(), KIMLIKLER)
        self.assertEqual(temiz["sira"], ["k958", "k938"])
        self.assertEqual(temiz["kartlar"]["k958"], {"secim": "simdi", "not": ""})
        self.assertEqual(temiz["captcha"]["portal"], "gib")

    def test_reddedilenler(self):
        kotu = [
            gecerli(surum=2),
            gecerli(dosya="../../etc/passwd"),
            gecerli(kartlar={"bilinmeyen": {"secim": "simdi"}}),
            gecerli(kartlar={"k938": {"secim": "hemen"}}),
            gecerli(kartlar={"k938": {"secim": "simdi", "yol": "x"}}),
            gecerli(sira=["k938", "k938"]),
            gecerli(sira=["../x"]),
            gecerli(captcha={"secim": "e"}),
            gecerli(captcha={"secim": "b", "portal": "luca"}),
            gecerli(ozet=""),
            gecerli(ozet="a" * 60001),
            gecerli(genelNot=5),
            [],
        ]
        for govde in kotu:
            with self.subTest(govde=str(govde)[:80]):
                with self.assertRaises(sunucu.SemaHatasi):
                    sunucu.dogrula(govde, KIMLIKLER)

    def test_gercek_veri_kimlikleri(self):
        veri = json.loads(sunucu.VERI.read_text(encoding="utf-8"))
        kimlikler = sunucu.kart_kimlikleri(veri)
        self.assertGreaterEqual(len(kimlikler), 15)
        for kid in kimlikler:
            self.assertRegex(kid, sunucu.KART_ID)
        self.assertEqual(len(veri["rakipler"]), 5)
        for r in veri["rakipler"]:
            self.assertTrue((sunucu.ASSETS / r["logo"]).is_file(), r["logo"])


class DosyaTesti(unittest.TestCase):
    def test_ust_uste_yazmaz(self):
        with tempfile.TemporaryDirectory() as d:
            dizin = Path(d)
            gun = dt.date(2026, 11, 29)
            a = sunucu.karar_dosyasi_yaz(dizin, {"n": 1}, gun)
            b = sunucu.karar_dosyasi_yaz(dizin, {"n": 2}, gun)
            self.assertEqual(a.name, "rakip-uzantilar-2026-11-29.json")
            self.assertEqual(b.name, "rakip-uzantilar-2026-11-29-2.json")
            self.assertEqual(json.loads(a.read_text(encoding="utf-8")), {"n": 1})
            self.assertEqual(a.parent, dizin)


if __name__ == "__main__":
    unittest.main()
