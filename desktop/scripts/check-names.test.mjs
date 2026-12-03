import assert from "node:assert/strict";
import { test } from "node:test";
import { turkishNames, turkishPart } from "./check-names.mjs";

const names = (source, language) => turkishNames(source, language).map(([line, name]) => `${line}:${name}`);

test("Türkçe ad her yazımda bulunur", () => {
  for (const name of ["mukellefAdi", "FisKes", "kayit_sayisi", "BELGE_TURU", "şifre", "HesapPlani", "firma"]) assert.ok(turkishPart(name), name);
  for (const name of ["taxpayerName", "isReady", "VoucherPost", "readLuca", "assert_ne", "Duration", "sicil_suffix", "Donem_id"]) assert.equal(turkishPart(name), undefined, name);
});

test("yorum, dizgi, düzenli ifade ve görünen metin denetlenmez", () => {
  assert.deepEqual(names('// firma seçilir\nvar company = "firma" /* belge */\nvar firma = `kayit`', "go"), ["3:firma"]);
  assert.deepEqual(names("let a = r#\"belge\"#; // kayit\nlet belge: &'static str = \"x\";", "rs"), ["2:belge"]);
  assert.deepEqual(names("const r = /oturum|sunucu/.test(s);\nconst sunucu = 'belge';", "ts"), ["2:sunucu"]);
  assert.deepEqual(names('const X = () => <p title="belge">Yeni belge</p>;\nconst Belge = 1;', "tsx"), ["2:Belge"]);
});
