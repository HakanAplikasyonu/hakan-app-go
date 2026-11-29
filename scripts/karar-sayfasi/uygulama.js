/* Karar sayfası (#947). Veri: docs/arastirma/rakip-uzantilar.json (yerel
 * sunucuda /veri.json). Salt okunur kopyada veri sayfaya gömülüdür
 * (#gomulu-veri); o kipte logo, kayıt ve gönderim yoktur. */
(function () {
  "use strict";

  var DEPO_ANAHTARI = "hakan-karar-947-v1";
  var TEMA_ANAHTARI = "hakan-karar-tema";
  var gomulu = document.getElementById("gomulu-veri");
  var SALT_OKUMA = !!gomulu;

  var veri = null;
  var durum = null;
  var kartHaritasi = {};
  var rakipHaritasi = {};

  /* ---------- yardımcılar ---------- */
  function $(id) { return document.getElementById(id); }
  function el(etiket, ozellikler) {
    var d = document.createElement(etiket);
    if (ozellikler) {
      Object.keys(ozellikler).forEach(function (k) {
        var v = ozellikler[k];
        if (v === undefined || v === null || v === false) return;
        if (k === "text") d.textContent = v;
        else if (k === "class") d.className = v;
        else if (k.indexOf("on") === 0) d.addEventListener(k.slice(2), v);
        else d.setAttribute(k, v === true ? "" : String(v));
      });
    }
    for (var i = 2; i < arguments.length; i++) {
      var c = arguments[i];
      if (c === null || c === undefined || c === false) continue;
      if (Array.isArray(c)) c.forEach(function (x) { if (x) d.appendChild(typeof x === "string" ? document.createTextNode(x) : x); });
      else d.appendChild(typeof c === "string" ? document.createTextNode(c) : c);
    }
    return d;
  }
  function depoOku(anahtar) {
    try { return window.localStorage.getItem(anahtar); } catch (e) { return null; }
  }
  function depoYaz(anahtar, deger) {
    try { window.localStorage.setItem(anahtar, deger); } catch (e) { /* depo kapalı olabilir */ }
  }
  function bugunISO() {
    var t = new Date();
    function iki(n) { return (n < 10 ? "0" : "") + n; }
    return t.getFullYear() + "-" + iki(t.getMonth() + 1) + "-" + iki(t.getDate());
  }
  function trTarih(iso) {
    var p = String(iso || "").split("-");
    return p.length === 3 ? p[2] + "." + p[1] + "." + p[0] : iso;
  }
  function secimAdi(id) {
    var s = veri.kararlar.secenekler.filter(function (x) { return x.id === id; })[0];
    return s ? s.ad : "Karar verilmedi";
  }
  function issueMetni(liste) {
    return (liste || []).map(function (n) { return "#" + n; }).join(", ");
  }

  /* ---------- tema ---------- */
  function temaUygula(tema) {
    var kok = document.documentElement;
    if (tema === "light" || tema === "dark") kok.setAttribute("data-theme", tema);
    else kok.removeAttribute("data-theme");
    var ad = tema === "light" ? "açık" : tema === "dark" ? "koyu" : "otomatik";
    var d = $("tema-dugme");
    d.setAttribute("aria-label", "Tema: " + ad + ". Değiştirmek için basın.");
    d.title = "Tema: " + ad;
    d.textContent = tema === "light" ? "☀" : tema === "dark" ? "☾" : "◐";
  }
  (function () {
    var tema = depoOku(TEMA_ANAHTARI) || "auto";
    temaUygula(tema);
    $("tema-dugme").addEventListener("click", function () {
      tema = tema === "auto" ? "light" : tema === "light" ? "dark" : "auto";
      temaUygula(tema);
      depoYaz(TEMA_ANAHTARI, tema);
    });
  })();

  /* ---------- durum ---------- */
  function bosDurum() {
    return { kartlar: {}, sira: [], captcha: { secim: null, portal: null, not: "" }, genelNot: "" };
  }
  function oneriDurumu() {
    var d = bosDurum();
    veri.kararlar.kartlar.forEach(function (k) { d.kartlar[k.id] = { secim: k.oneri, not: "" }; });
    d.captcha.secim = veri.captcha.oneri;
    return d;
  }
  function durumYukle() {
    if (SALT_OKUMA) return oneriDurumu();
    var d = bosDurum();
    var ham = depoOku(DEPO_ANAHTARI);
    if (!ham) return d;
    try {
      var o = JSON.parse(ham);
      var secimler = veri.kararlar.secenekler.map(function (s) { return s.id; });
      if (o && typeof o.kartlar === "object") {
        Object.keys(o.kartlar).forEach(function (id) {
          var k = o.kartlar[id];
          if (!kartHaritasi[id] || !k) return;
          d.kartlar[id] = {
            secim: secimler.indexOf(k.secim) >= 0 ? k.secim : null,
            not: typeof k.not === "string" ? k.not.slice(0, 2000) : ""
          };
        });
      }
      if (Array.isArray(o.sira)) d.sira = o.sira.filter(function (id, i) { return kartHaritasi[id] && o.sira.indexOf(id) === i; });
      if (o.captcha && typeof o.captcha === "object") {
        if (["a", "b", "c", "d"].indexOf(o.captcha.secim) >= 0) d.captcha.secim = o.captcha.secim;
        if (["sgk", "gib"].indexOf(o.captcha.portal) >= 0) d.captcha.portal = o.captcha.portal;
        if (typeof o.captcha.not === "string") d.captcha.not = o.captcha.not.slice(0, 4000);
      }
      if (typeof o.genelNot === "string") d.genelNot = o.genelNot.slice(0, 4000);
    } catch (e) { /* bozuk kayıt: baştan başla */ }
    return d;
  }
  function kaydet() {
    if (SALT_OKUMA) return;
    depoYaz(DEPO_ANAHTARI, JSON.stringify(durum));
  }
  function kartSecimi(id) { return (durum.kartlar[id] && durum.kartlar[id].secim) || null; }
  function simdiSirasi() {
    var simdi = veri.kararlar.kartlar.filter(function (k) { return kartSecimi(k.id) === "simdi"; }).map(function (k) { return k.id; });
    var sira = durum.sira.filter(function (id) { return simdi.indexOf(id) >= 0; });
    simdi.forEach(function (id) { if (sira.indexOf(id) < 0) sira.push(id); });
    durum.sira = sira;
    return sira;
  }

  /* ---------- 1. Rakipler ---------- */
  function logoOgesi(r, kucuk) {
    var rozet = el("span", { class: "rozet", "aria-hidden": "true", text: r.kisa });
    if (SALT_OKUMA || !r.logo) return rozet;
    var img = el("img", { class: "logo", src: "assets/" + r.logo, alt: "", width: kucuk ? 28 : 44, height: kucuk ? 28 : 44, loading: "lazy", "data-logo": r.id });
    img.addEventListener("error", function () { if (img.parentNode) img.parentNode.replaceChild(rozet, img); });
    return img;
  }
  function rakipKartlari() {
    var kap = $("rakipler");
    veri.rakipler.forEach(function (r) {
      kap.appendChild(el("article", { class: "rakip", "data-rakip": r.id },
        el("div", { class: "rakip-bas" }, logoOgesi(r),
          el("div", null, el("h3", { text: r.ad }), el("p", { class: "firma", text: r.firma }))),
        el("p", { text: r.ozet }),
        el("dl", null,
          el("dt", { text: "Nerede" }), el("dd", { text: r.ekran }),
          el("dt", { text: "Kullanıcı" }), el("dd", { text: r.kullanici }),
          el("dt", { text: "Puan" }), el("dd", { text: r.puan }),
          el("dt", { text: "İş modeli" }), el("dd", { text: r.isModeli }),
          el("dt", { text: "Fiyat" }), el("dd", { text: r.fiyat }),
          el("dt", { text: "Risk" }), el("dd", null, el("span", { class: "etiket " + (r.risk.indexOf("Yüksek") === 0 || r.risk.indexOf("yüksek") > 0 ? "Yuksek" : "Orta"), text: r.risk + " risk" }))
        )
      ));
    });
    var hakan = el("article", { class: "rakip", "data-rakip": "hakan" },
      el("div", { class: "rakip-bas" }, el("span", { class: "rozet hakan", "aria-hidden": "true", text: "H" }),
        el("div", null, el("h3", { text: "HAKAN (biz)" }), el("p", { class: "firma", text: "Masaüstü yardımcısı + Ofis Yardımcısı + WhatsApp uzantısı" }))),
      el("p", { text: "Şifre yalnız ofis bilgisayarındaki kasada, son düğme her zaman insanda. Önce şifre ve kod gerektirmeyen işler, sonra portal girişi." }));
    kap.appendChild(hakan);
    var notlar = $("notlar");
    (veri.notlar || []).forEach(function (n) { notlar.appendChild(el("li", { text: n })); });
  }

  function matris() {
    var m = veri.matris;
    var lejant = $("lejant");
    Object.keys(m.durumlar).forEach(function (k) {
      lejant.appendChild(el("span", null, m.durumlar[k].simge + " " + m.durumlar[k].ad));
    });
    var sutunlar = m.sutunlar.map(function (id) {
      if (id === "hakan") return { id: "hakan", ad: m.hakanAd, kisa: "H" };
      return rakipHaritasi[id];
    });
    var bas = el("tr", null, el("th", { scope: "col", text: "Özellik" }));
    sutunlar.forEach(function (s) {
      var logo = s.id === "hakan" ? el("span", { class: "rozet hakan", "aria-hidden": "true", text: "H" }) : logoOgesi(s, true);
      bas.appendChild(el("th", { scope: "col", class: s.id === "hakan" ? "hakan" : null }, logo, el("div", { text: s.id === "hakan" ? "HAKAN" : s.ad })));
    });
    var govde = el("tbody");
    var aciklama = $("hucre-aciklama");
    var acikDugme = null;
    m.gruplar.forEach(function (g, gi) {
      govde.appendChild(el("tr", { class: "grup", "data-grup": gi }, el("th", { colspan: sutunlar.length + 1, scope: "colgroup", text: g.ad })));
      g.satirlar.forEach(function (s) {
        var h = s.hucreler.hakan ? s.hucreler.hakan[0] : "yok";
        var riskli = m.sutunlar.some(function (id) { return id !== "hakan" && s.hucreler[id] && (s.hucreler[id][0] === "yanlis" || s.hucreler[id][0] === "eksik"); });
        var tr = el("tr", { "data-grup-satir": gi, "data-hakanda-yok": h === "yok" || h === "eksik" ? "1" : "0", "data-riskli": riskli ? "1" : "0" },
          el("th", { scope: "row", text: s.ozellik }));
        sutunlar.forEach(function (sut) {
          var hc = s.hucreler[sut.id] || ["yok", "Bilgi yok."];
          var d = m.durumlar[hc[0]];
          var dugme = el("button", {
            type: "button", class: "hucre", "aria-expanded": "false", "aria-controls": "hucre-aciklama",
            "aria-label": (sut.id === "hakan" ? "HAKAN" : sut.ad) + ", " + s.ozellik + ": " + d.ad,
            "data-durum": hc[0], text: d.simge
          });
          dugme.addEventListener("click", function () {
            if (acikDugme === dugme) {
              dugme.setAttribute("aria-expanded", "false");
              aciklama.hidden = true; acikDugme = null; return;
            }
            if (acikDugme) acikDugme.setAttribute("aria-expanded", "false");
            acikDugme = dugme;
            dugme.setAttribute("aria-expanded", "true");
            aciklama.textContent = "";
            aciklama.appendChild(el("strong", { text: (sut.id === "hakan" ? "HAKAN" : sut.ad) + " · " + s.ozellik + ": " }));
            aciklama.appendChild(el("span", { class: "etiket " + (hc[0] === "yok" ? "notr" : hc[0]), text: d.simge + " " + d.ad }));
            aciklama.appendChild(document.createTextNode(" " + hc[1]));
            aciklama.hidden = false;
          });
          tr.appendChild(el("td", { class: sut.id === "hakan" ? "hakan" : null }, dugme));
        });
        govde.appendChild(tr);
      });
    });
    var tablo = el("table", { class: "matris", id: "matris" }, el("caption", { class: "gizli", text: "Rakipler ve HAKAN özellik karşılaştırması" }), el("thead", null, bas), govde);
    $("matris-kap").appendChild(tablo);
    var bosSatir = el("p", { class: "bos", id: "matris-bos", hidden: true, text: "Bu filtrelere uyan satır yok." });
    $("matris-kap").after(bosSatir);

    function filtrele() {
      var yok = $("f-hakanda-yok").checked, riskli = $("f-riskli").checked;
      var gorunen = 0;
      m.gruplar.forEach(function (g, gi) {
        var satirlar = govde.querySelectorAll('tr[data-grup-satir="' + gi + '"]');
        var grupta = 0;
        satirlar.forEach(function (tr) {
          var goster = (!yok || tr.getAttribute("data-hakanda-yok") === "1") && (!riskli || tr.getAttribute("data-riskli") === "1");
          tr.hidden = !goster;
          if (goster) grupta++;
        });
        govde.querySelector('tr[data-grup="' + gi + '"]').hidden = grupta === 0;
        gorunen += grupta;
      });
      bosSatir.hidden = gorunen > 0;
    }
    $("f-hakanda-yok").addEventListener("change", filtrele);
    $("f-riskli").addEventListener("change", filtrele);
  }

  function gucluZayif() {
    var kap = $("guclu-zayif");
    veri.rakipler.forEach(function (r) {
      kap.appendChild(el("article", { class: "guc" },
        el("h3", null, logoOgesi(r, true), r.ad),
        el("p", { class: "alt-baslik", text: "Güçlü yönleri" }),
        el("ul", { class: "arti" }, r.guclu.map(function (x) { return el("li", { text: x }); })),
        el("p", { class: "alt-baslik", text: "Eksik ya da riskli yönleri" }),
        el("ul", { class: "eksi" }, r.zayif.map(function (x) { return el("li", { text: x }); })),
        el("details", { class: "teknik" }, el("summary", { text: "Teknik ayrıntı" }), el("p", { text: r.teknik + " Kaynak: docs/arastirma/" + r.rapor + " (#" + r.issue + ")." }))
      ));
    });
  }

  /* ---------- 2. Karar kartları ---------- */
  var seciliGrup = "hepsi";
  function kartlar() {
    var filtre = $("grup-filtre");
    var gruplar = [{ id: "hepsi", ad: "Hepsi" }].concat(veri.kararlar.gruplar);
    gruplar.forEach(function (g) {
      filtre.appendChild(el("button", {
        type: "button", class: "grup-dugme", "aria-pressed": g.id === seciliGrup ? "true" : "false", "data-grup": g.id, text: g.ad,
        onclick: function () {
          seciliGrup = g.id;
          filtre.querySelectorAll(".grup-dugme").forEach(function (b) { b.setAttribute("aria-pressed", b.getAttribute("data-grup") === g.id ? "true" : "false"); });
          kartFiltrele();
        }
      }));
    });
    $("f-bekleyen").addEventListener("change", kartFiltrele);

    var kap = $("kart-gruplari");
    veri.kararlar.gruplar.forEach(function (g) {
      var izgara = el("div", { class: "kart-izgara" });
      veri.kararlar.kartlar.filter(function (k) { return k.grup === g.id; }).forEach(function (k) { izgara.appendChild(kartOgesi(k)); });
      kap.appendChild(el("section", { class: "kart-grup", "data-grup": g.id, "aria-label": g.ad }, el("h3", { text: g.ad }), el("p", { text: g.aciklama }), izgara));
    });
    if (SALT_OKUMA) $("onerileri-uygula").hidden = true;
    $("onerileri-uygula").addEventListener("click", function () {
      veri.kararlar.kartlar.forEach(function (k) {
        if (!kartSecimi(k.id)) {
          durum.kartlar[k.id] = { secim: k.oneri, not: (durum.kartlar[k.id] && durum.kartlar[k.id].not) || "" };
          var r = document.querySelector('input[name="k-' + k.id + '"][value="' + k.oneri + '"]');
          if (r) r.checked = true;
        }
      });
      degisti();
    });
  }
  function kartOgesi(k) {
    var rakipAdlari = (k.rakipler || []).map(function (id) { return rakipHaritasi[id] ? rakipHaritasi[id].ad : id; });
    var secimler = el("fieldset", { class: "secimler" }, el("legend", { text: k.baslik + " için karar" }));
    veri.kararlar.secenekler.forEach(function (s) {
      var girdi = el("input", { type: "radio", name: "k-" + k.id, value: s.id, disabled: SALT_OKUMA });
      if (kartSecimi(k.id) === s.id) girdi.checked = true;
      girdi.addEventListener("change", function () {
        durum.kartlar[k.id] = { secim: s.id, not: (durum.kartlar[k.id] && durum.kartlar[k.id].not) || "" };
        degisti();
      });
      secimler.appendChild(el("label", { class: "secim" }, girdi, el("span", null, s.ad, s.id === k.oneri ? el("small", { class: "oneri-isaret", text: "önerimiz" }) : null)));
    });
    var notAlani = null;
    if (!SALT_OKUMA) {
      var nid = "not-" + k.id;
      notAlani = [
        el("label", { class: "not-etiket", for: nid, text: "Not (isteğe bağlı)" }),
        el("textarea", { id: nid, rows: 2, maxlength: 2000 })
      ];
      notAlani[1].value = (durum.kartlar[k.id] && durum.kartlar[k.id].not) || "";
      notAlani[1].addEventListener("input", function (e) {
        var mevcut = durum.kartlar[k.id] || { secim: null, not: "" };
        mevcut.not = e.target.value.slice(0, 2000);
        durum.kartlar[k.id] = mevcut;
        kaydet(); ozet();
      });
    }
    return el("article", { class: "kart", id: "kart-" + k.id, "data-kart": k.id },
      el("div", { class: "meta" },
        k.issue && k.issue.length ? el("span", { class: "etiket notr", text: issueMetni(k.issue) }) : el("span", { class: "etiket notr", text: "Yapılmaması önerilen yöntem" }),
        el("span", { class: "etiket notr", text: veri.kararlar.buyukluklar[k.buyukluk] || k.buyukluk })),
      el("h4", { text: k.baslik }),
      el("dl", null,
        el("dt", { text: "Ne" }), el("dd", { text: k.ne }),
        el("dt", { text: "Ofise faydası" }), el("dd", { text: k.fayda }),
        el("dt", { text: "Riski" }), el("dd", { text: k.risk }),
        el("dt", { text: "İş büyüklüğü" }), el("dd", { text: (veri.kararlar.buyukluklar[k.buyukluk] || k.buyukluk) + (k.sure && k.sure !== "—" ? " · " + k.sure : "") }),
        el("dt", { text: "Hangi rakipte" }), el("dd", { text: rakipAdlari.length ? rakipAdlari.join(", ") : "Rakiplerde yok; bizim ihtiyacımız" })),
      el("p", { class: "oneri" }, el("strong", { text: "Önerimiz: " + secimAdi(k.oneri) + ". " }), k.gerekce),
      secimler,
      notAlani
    );
  }
  function kartFiltrele() {
    var bekleyen = $("f-bekleyen").checked;
    document.querySelectorAll(".kart-grup").forEach(function (sec) {
      var grupUyar = seciliGrup === "hepsi" || sec.getAttribute("data-grup") === seciliGrup;
      var gorunen = 0;
      sec.querySelectorAll(".kart").forEach(function (kart) {
        var goster = grupUyar && (!bekleyen || !kartSecimi(kart.getAttribute("data-kart")));
        kart.hidden = !goster;
        if (goster) gorunen++;
      });
      sec.hidden = gorunen === 0;
    });
  }

  /* ---------- sıralama ---------- */
  var surukleId = null;
  function siraTasi(id, yeniIndeks) {
    var sira = simdiSirasi().slice();
    var eski = sira.indexOf(id);
    if (eski < 0 || yeniIndeks < 0 || yeniIndeks >= sira.length) return;
    sira.splice(eski, 1);
    sira.splice(yeniIndeks, 0, id);
    durum.sira = sira;
    kaydet(); siraCiz(); ozet();
  }
  function siraCiz(odak) {
    var ol = $("sira");
    var sira = simdiSirasi();
    ol.textContent = "";
    $("sira-bos").hidden = sira.length > 0;
    sira.forEach(function (id, i) {
      var k = kartHaritasi[id];
      var yukari = el("button", { type: "button", "aria-label": k.baslik + ": yukarı taşı", "data-yon": "yukari", disabled: i === 0 || SALT_OKUMA, text: "↑" });
      var asagi = el("button", { type: "button", "aria-label": k.baslik + ": aşağı taşı", "data-yon": "asagi", disabled: i === sira.length - 1 || SALT_OKUMA, text: "↓" });
      yukari.addEventListener("click", function () { siraTasi(id, i - 1); siraOdak(id, "yukari"); });
      asagi.addEventListener("click", function () { siraTasi(id, i + 1); siraOdak(id, "asagi"); });
      var li = el("li", { draggable: SALT_OKUMA ? "false" : "true", "data-id": id },
        el("span", { class: "tut", "aria-hidden": "true", text: "⋮⋮" }),
        el("span", { class: "sira-ad", text: k.baslik + (k.issue.length ? " (" + issueMetni(k.issue) + ")" : "") }),
        yukari, asagi);
      li.addEventListener("dragstart", function (e) {
        surukleId = id; li.classList.add("surukleniyor");
        try { e.dataTransfer.setData("text/plain", id); e.dataTransfer.effectAllowed = "move"; } catch (x) { /* eski tarayıcı */ }
      });
      li.addEventListener("dragend", function () { surukleId = null; li.classList.remove("surukleniyor"); });
      li.addEventListener("dragover", function (e) { if (surukleId) { e.preventDefault(); li.classList.add("hedef"); } });
      li.addEventListener("dragleave", function () { li.classList.remove("hedef"); });
      li.addEventListener("drop", function (e) {
        e.preventDefault(); li.classList.remove("hedef");
        if (surukleId && surukleId !== id) siraTasi(surukleId, simdiSirasi().indexOf(id));
      });
      ol.appendChild(li);
    });
    if (odak) odak();
  }
  function siraOdak(id, yon) {
    var li = document.querySelector('#sira li[data-id="' + id + '"]');
    if (!li) return;
    var b = li.querySelector('button[data-yon="' + yon + '"]');
    if (b && b.disabled) b = li.querySelector('button:not([disabled])');
    if (b) b.focus();
  }

  /* ---------- 3. Captcha ---------- */
  function mdSatirIci(metin) {
    var kap = document.createDocumentFragment();
    var re = /(\*\*[^*]+\*\*|`[^`]+`)/g;
    var son = 0, m;
    while ((m = re.exec(metin)) !== null) {
      if (m.index > son) kap.appendChild(document.createTextNode(metin.slice(son, m.index)));
      var t = m[0];
      if (t.charAt(0) === "*") kap.appendChild(el("strong", { text: t.slice(2, -2) }));
      else kap.appendChild(el("code", { text: t.slice(1, -1) }));
      son = re.lastIndex;
    }
    if (son < metin.length) kap.appendChild(document.createTextNode(metin.slice(son)));
    return kap;
  }
  function markdownCiz(md, hedef) {
    var satirlar = md.replace(/\r\n/g, "\n").split("\n");
    var i = 0;
    function hucreler(s) { return s.trim().replace(/^\||\|$/g, "").split("|").map(function (x) { return x.trim(); }); }
    while (i < satirlar.length) {
      var s = satirlar[i];
      if (!s.trim()) { i++; continue; }
      var h = /^(#{1,4})\s+(.*)$/.exec(s);
      if (h) { hedef.appendChild(el("h" + Math.min(h[1].length, 4), null, mdSatirIci(h[2]))); i++; continue; }
      if (/^>\s?/.test(s)) {
        var bq = el("blockquote");
        while (i < satirlar.length && /^>\s?/.test(satirlar[i])) { bq.appendChild(el("p", null, mdSatirIci(satirlar[i].replace(/^>\s?/, "")))); i++; }
        hedef.appendChild(bq); continue;
      }
      if (/^\|/.test(s)) {
        var tablo = el("table"), tb = el("tbody");
        var ilk = true;
        while (i < satirlar.length && /^\|/.test(satirlar[i])) {
          var c = hucreler(satirlar[i]);
          i++;
          if (c.every(function (x) { return /^:?-{2,}:?$/.test(x); })) continue;
          if (ilk && c.every(function (x) { return x === ""; })) { ilk = false; continue; }
          var tr = el("tr");
          c.forEach(function (x) { tr.appendChild(el(ilk ? "th" : "td", null, mdSatirIci(x))); });
          ilk = false;
          tb.appendChild(tr);
        }
        tablo.appendChild(tb); hedef.appendChild(tablo); continue;
      }
      if (/^(\d+\.|-)\s+/.test(s)) {
        var sirali = /^\d+\./.test(s);
        var liste = el(sirali ? "ol" : "ul");
        while (i < satirlar.length && (sirali ? /^\d+\.\s+/ : /^-\s+/).test(satirlar[i])) {
          liste.appendChild(el("li", null, mdSatirIci(satirlar[i].replace(/^(\d+\.|-)\s+/, "")))); i++;
        }
        hedef.appendChild(liste); continue;
      }
      var p = [];
      while (i < satirlar.length && satirlar[i].trim() && !/^(#|>|\||-\s|\d+\.\s)/.test(satirlar[i])) { p.push(satirlar[i].trim()); i++; }
      if (!p.length) { p.push(s.trim()); i++; }
      hedef.appendChild(el("p", null, mdSatirIci(p.join(" "))));
    }
  }
  function captcha(taslak) {
    var c = veri.captcha;
    $("captcha-baslik").textContent = "3. " + c.baslik;
    $("captcha-giris").textContent = c.giris;
    $("captcha-durum").textContent = c.durum;
    $("belge-yolu").textContent = c.belge;
    if (taslak) markdownCiz(taslak, $("belge"));
    else $("belge").appendChild(el("p", { text: "Taslak yüklenemedi. Depoda: " + c.belge }));
    c.akis.forEach(function (a) { $("akis").appendChild(el("li", null, a.adim, el("small", { text: a.not }))); });
    c.akisYan.forEach(function (a) { $("akis-yan").appendChild(el("li", { text: a })); });
    c.sinirlar.forEach(function (a) { $("sinirlar").appendChild(el("li", { text: a })); });
    c.riskler.forEach(function (r) { $("riskler").appendChild(el("div", { class: "risk" }, el("p", { text: r.risk }), el("p", { class: "azaltma", text: r.azaltma }))); });
    $("captcha-teknik").textContent = c.teknik;
    var oneri = c.secenekler.filter(function (s) { return s.id === c.oneri; })[0];
    $("captcha-oneri").textContent = "";
    $("captcha-oneri").appendChild(el("strong", { text: "Önerimiz: " + (oneri ? oneri.ad : "") + ". " }));
    $("captcha-oneri").appendChild(document.createTextNode(c.gerekce));

    var fs = $("captcha-secim");
    c.secenekler.forEach(function (s) {
      var g = el("input", { type: "radio", name: "captcha", value: s.id, disabled: SALT_OKUMA });
      if (durum.captcha.secim === s.id) g.checked = true;
      g.addEventListener("change", function () { durum.captcha.secim = s.id; portalGoster(); degisti(); });
      fs.appendChild(el("label", { class: "secim" }, g, el("span", null, el("strong", { text: s.ad }), s.id === c.oneri ? el("small", { class: "oneri-isaret", text: "önerimiz" }) : null, el("small", { text: s.aciklama }))));
    });
    var pf = $("captcha-portal");
    c.portallar.forEach(function (p) {
      var g = el("input", { type: "radio", name: "captcha-portal", value: p.id, disabled: SALT_OKUMA });
      if (durum.captcha.portal === p.id) g.checked = true;
      g.addEventListener("change", function () { durum.captcha.portal = p.id; degisti(); });
      pf.appendChild(el("label", { class: "secim" }, g, el("span", { text: p.ad })));
    });
    function portalGoster() { pf.hidden = durum.captcha.secim !== "b"; }
    portalGoster();
    var not = $("captcha-not");
    if (SALT_OKUMA) { not.hidden = true; not.previousElementSibling.hidden = true; }
    not.value = durum.captcha.not;
    not.addEventListener("input", function () { durum.captcha.not = not.value.slice(0, 4000); kaydet(); ozet(); });
  }

  /* ---------- 4. Özet ---------- */
  function captchaMetni() {
    var c = veri.captcha;
    var s = c.secenekler.filter(function (x) { return x.id === durum.captcha.secim; })[0];
    if (!s) return "Karar verilmedi";
    var m = s.ad + ": " + s.aciklama;
    if (s.id === "b") {
      var p = c.portallar.filter(function (x) { return x.id === durum.captcha.portal; })[0];
      m += " Seçilen: " + (p ? p.ad : "henüz seçilmedi") + ".";
    }
    return m;
  }
  function markdownOzet() {
    var satir = [];
    var kartlarListe = veri.kararlar.kartlar;
    function baslikIssue(k) { return k.baslik + (k.issue.length ? " (" + issueMetni(k.issue) + ")" : ""); }
    satir.push("## Rakip uzantılar: Oğuz Bey'in kararları (#947)");
    satir.push("");
    satir.push("Tarih: " + trTarih(bugunISO()) + " · Veri dosyası tarihi: " + trTarih(veri.tarih));
    satir.push("");
    satir.push("### Şimdi yapılacaklar (sırayla)");
    var sira = simdiSirasi();
    if (!sira.length) satir.push("_Yok._");
    sira.forEach(function (id, i) { satir.push((i + 1) + ". " + baslikIssue(kartHaritasi[id])); });
    [["sonra", "Sonra yapılacaklar"], ["hayir", "Yapılmayacaklar"], ["gorusme", "Görüşülecekler"], [null, "Karar verilmeyenler"]].forEach(function (g) {
      var liste = kartlarListe.filter(function (k) { return kartSecimi(k.id) === g[0]; });
      if (!liste.length) return;
      satir.push(""); satir.push("### " + g[1]);
      liste.forEach(function (k) { satir.push("- " + baslikIssue(k)); });
    });
    satir.push(""); satir.push("### Güvenlik kodu (captcha) açık rıza modeli");
    satir.push(captchaMetni());
    if (durum.captcha.not.trim()) { satir.push(""); satir.push("Not: " + durum.captcha.not.trim()); }
    var notlu = kartlarListe.filter(function (k) { return durum.kartlar[k.id] && durum.kartlar[k.id].not && durum.kartlar[k.id].not.trim(); });
    if (notlu.length) {
      satir.push(""); satir.push("### Kart notları");
      notlu.forEach(function (k) { satir.push("- **" + k.baslik + "** (" + secimAdi(kartSecimi(k.id)) + "): " + durum.kartlar[k.id].not.trim().replace(/\s*\n\s*/g, " ")); });
    }
    if (durum.genelNot.trim()) { satir.push(""); satir.push("### Genel not"); satir.push(durum.genelNot.trim()); }
    satir.push(""); satir.push("_Karar sayfasından gönderildi (`make karar-sayfasi`)._");
    return satir.join("\n");
  }
  function ozet() {
    var kap = $("ozet-icerik");
    kap.textContent = "";
    if (SALT_OKUMA) kap.appendChild(el("div", { class: "kutu bilgi", text: "Bu salt okunur kopyada seçimler yerine önerilerimiz gösterilir. Kararlar yerel sayfada toplanır." }));
    var sayilar = el("div", { class: "ozet-sayilar" });
    veri.kararlar.secenekler.concat([{ id: null, ad: "Karar bekleyen" }]).forEach(function (s) {
      var n = veri.kararlar.kartlar.filter(function (k) { return kartSecimi(k.id) === s.id; }).length;
      sayilar.appendChild(el("div", { class: "sayi", "data-sayi": s.id || "bekleyen" }, el("b", { text: String(n) }), el("span", { text: s.ad })));
    });
    kap.appendChild(sayilar);
    var tb = el("tbody");
    veri.kararlar.kartlar.forEach(function (k) {
      var s = kartSecimi(k.id);
      var sira = simdiSirasi().indexOf(k.id);
      tb.appendChild(el("tr", null,
        el("td", null, el("a", { href: "#kart-" + k.id, text: k.baslik })),
        el("td", { text: issueMetni(k.issue) || "—" }),
        el("td", null, el("span", { class: "etiket " + (s === "simdi" ? "iyi" : s === "hayir" ? "yanlis" : s === "gorusme" ? "eksik" : "notr"), text: secimAdi(s) + (sira >= 0 ? " · " + (sira + 1) + ". sıra" : "") })),
        el("td", { text: (durum.kartlar[k.id] && durum.kartlar[k.id].not) || "" })));
    });
    kap.appendChild(el("div", { class: "ozet-kap" }, el("table", { class: "ozet-tablo" },
      el("thead", null, el("tr", null, el("th", { text: "Kart" }), el("th", { text: "Issue" }), el("th", { text: "Karar" }), el("th", { text: "Not" }))), tb)));
    kap.appendChild(el("h3", { text: "Güvenlik kodu kararı" }));
    kap.appendChild(el("p", { id: "ozet-captcha", text: captchaMetni() }));
    if (durum.captcha.not.trim()) kap.appendChild(el("p", { class: "aciklama-kucuk", text: "Not: " + durum.captcha.not }));
  }

  /* ---------- ilerleme ve menü ---------- */
  function ilerleme() {
    var toplam = veri.kararlar.kartlar.length + 1;
    var verilen = veri.kararlar.kartlar.filter(function (k) { return kartSecimi(k.id); }).length + (durum.captcha.secim ? 1 : 0);
    if (SALT_OKUMA) {
      $("ilerleme-metin").textContent = "Salt okunur kopya: önerilerimiz işaretli.";
      return;
    }
    $("ilerleme-dolu").style.width = Math.round((verilen / toplam) * 100) + "%";
    $("ilerleme-metin").textContent = verilen + " / " + toplam + " karar verildi";
  }
  function kaydirmaIlerlemesi() {
    if (!SALT_OKUMA) return;
    var h = document.documentElement;
    var oran = h.scrollHeight > h.clientHeight ? h.scrollTop / (h.scrollHeight - h.clientHeight) : 0;
    $("ilerleme-dolu").style.width = Math.round(oran * 100) + "%";
  }
  function menuIzle() {
    var linkler = document.querySelectorAll(".menu a");
    if (!("IntersectionObserver" in window)) return;
    var gozlemci = new IntersectionObserver(function (girdiler) {
      girdiler.forEach(function (g) {
        if (!g.isIntersecting) return;
        linkler.forEach(function (a) {
          if (a.getAttribute("data-bolum") === g.target.id) { a.classList.add("etkin"); a.setAttribute("aria-current", "true"); }
          else { a.classList.remove("etkin"); a.removeAttribute("aria-current"); }
        });
      });
    }, { rootMargin: "-40% 0px -55% 0px" });
    ["giris", "kararlar", "captcha", "ozet"].forEach(function (id) { gozlemci.observe($(id)); });
  }

  function degisti() {
    var simdi = simdiSirasi();
    document.querySelectorAll(".kart").forEach(function (k) { k.classList.toggle("secili-simdi", simdi.indexOf(k.getAttribute("data-kart")) >= 0); });
    kaydet(); siraCiz(); ozet(); ilerleme();
  }

  /* ---------- gönderim ---------- */
  function sonucGoster(tur, dugumler, vurgula) {
    var s = $("gonder-sonuc");
    s.className = "kutu " + tur;
    s.textContent = "";
    dugumler.forEach(function (d) { s.appendChild(typeof d === "string" ? document.createTextNode(d) : d); });
    s.hidden = false;
    $("kopyala").classList.toggle("vurgulu", !!vurgula);
    $("indir").classList.toggle("vurgulu", !!vurgula);
  }
  function gonderimGovdesi() {
    return { surum: 1, kartlar: durum.kartlar, sira: simdiSirasi(), captcha: durum.captcha, genelNot: durum.genelNot, ozet: markdownOzet() };
  }
  function gonder() {
    var dugme = $("gonder");
    var oturumMeta = document.querySelector('meta[name="karar-oturum"]');
    var oturum = oturumMeta ? oturumMeta.getAttribute("content") : "";
    if (!oturum || oturum.indexOf("__") === 0) {
      sonucGoster("hata", ["Sayfa yerel sunucu olmadan açılmış; gönderilemedi. Aşağıdaki \"Özeti kopyala\" ya da \"Dosya olarak indir\" düğmelerini kullanın."], true);
      return;
    }
    dugme.disabled = true;
    dugme.textContent = "Gönderiliyor…";
    fetch("api/kararlar", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Karar-Oturum": oturum },
      body: JSON.stringify(gonderimGovdesi())
    }).then(function (y) {
      return y.json().then(function (j) { return { ok: y.ok, j: j }; });
    }).then(function (s) {
      if (!s.ok) throw new Error(s.j && s.j.hata ? s.j.hata : "sunucu hatası");
      var parcalar = [el("strong", { text: "Kararlar kaydedildi. " }), "Dosya: ", el("code", { text: s.j.dosya }), ". "];
      var y = s.j.yorum || {};
      if (y.durum === "gonderildi") {
        parcalar.push("Özet issue #947'ye yorum olarak eklendi.");
        if (y.baglanti) { parcalar.push(" "); parcalar.push(el("a", { href: y.baglanti, target: "_blank", rel: "noopener", text: "Yorumu aç" })); }
        sonucGoster("basari", parcalar, false);
      } else {
        parcalar.push((y.mesaj || "Yorum gönderilemedi.") + " Özeti issue'ya elle eklemek için \"Özeti kopyala\"yı kullanın.");
        sonucGoster("uyari", parcalar, true);
      }
    }).catch(function (h) {
      sonucGoster("hata", ["Gönderilemedi (" + (h && h.message ? h.message : "bağlantı yok") + "). Seçimleriniz bu tarayıcıda duruyor. \"Özeti kopyala\" ya da \"Dosya olarak indir\" ile devam edebilirsiniz."], true);
    }).then(function () {
      dugme.disabled = false;
      dugme.textContent = "Kararlarımı gönder";
    });
  }
  function kopyala() {
    var metin = markdownOzet();
    function eskiYol() {
      var t = el("textarea", { class: "gizli", readonly: true });
      t.value = metin;
      document.body.appendChild(t);
      t.select();
      var ok = false;
      try { ok = document.execCommand("copy"); } catch (e) { ok = false; }
      document.body.removeChild(t);
      return ok;
    }
    function bitti(ok) {
      sonucGoster(ok ? "basari" : "hata", [ok ? "Özet panoya kopyalandı. GitHub'da issue #947'ye yapıştırabilirsiniz." : "Kopyalanamadı. \"Dosya olarak indir\" düğmesini kullanın."], false);
    }
    try {
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(metin).then(function () { bitti(true); }, function () { bitti(eskiYol()); });
        return;
      }
    } catch (e) { /* eski yola düş */ }
    bitti(eskiYol());
  }
  function indir() {
    var kayit = gonderimGovdesi();
    kayit.issue = 947;
    kayit.olusturma = new Date().toISOString();
    kayit.veriTarihi = veri.tarih;
    var blob = new Blob([JSON.stringify(kayit, null, 2) + "\n"], { type: "application/json" });
    var url = URL.createObjectURL(blob);
    var a = el("a", { href: url, download: "rakip-uzantilar-" + bugunISO() + ".json" });
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
    sonucGoster("basari", ["Dosya indirildi: rakip-uzantilar-" + bugunISO() + ".json. İçinde kararlar ve okunur özet var."], false);
  }

  /* ---------- açılış ---------- */
  function hazirla(taslak) {
    veri.rakipler.forEach(function (r) { rakipHaritasi[r.id] = r; });
    veri.kararlar.kartlar.forEach(function (k) { kartHaritasi[k.id] = k; });
    durum = durumYukle();
    simdiSirasi();

    $("ust-baslik").textContent = "HAKAN · Issue #" + veri.issue + " · " + trTarih(veri.tarih);
    $("baslik").textContent = veri.baslik;
    $("aciklama").textContent = veri.aciklama;
    $("salt-okuma-notu").hidden = !SALT_OKUMA;
    $("kaynaklar").textContent = "Kaynaklar: " + veri.kaynaklar.join(" · ") + ". Hukuki değerlendirmeler görüş değildir.";

    rakipKartlari();
    matris();
    gucluZayif();
    kartlar();
    captcha(taslak);

    var genel = $("genel-not");
    genel.value = durum.genelNot;
    genel.addEventListener("input", function () { durum.genelNot = genel.value.slice(0, 4000); kaydet(); ozet(); });
    if (SALT_OKUMA) {
      genel.hidden = true; genel.previousElementSibling.hidden = true;
      $("gonder-alani").hidden = true;
    }
    $("gonder").addEventListener("click", gonder);
    $("kopyala").addEventListener("click", kopyala);
    $("indir").addEventListener("click", indir);

    $("yukleniyor").hidden = true;
    ["giris", "kararlar", "captcha", "ozet", "alt"].forEach(function (id) { $(id).hidden = false; });
    degisti();
    menuIzle();
    window.addEventListener("scroll", kaydirmaIlerlemesi, { passive: true });
    kaydirmaIlerlemesi();
    document.body.setAttribute("data-hazir", "1");
  }
  function hata(m) {
    $("yukleniyor").hidden = true;
    var h = $("yukleme-hatasi");
    h.textContent = m;
    h.hidden = false;
  }

  if (SALT_OKUMA) {
    try {
      var g = JSON.parse(gomulu.textContent);
      veri = g.veri;
      hazirla(g.taslak);
    } catch (e) { hata("Sayfa çizilemedi: " + (e && e.message ? e.message : e)); }
  } else {
    Promise.all([
      fetch("veri.json").then(function (y) { if (!y.ok) throw new Error("veri"); return y.json(); }),
      fetch("taslak.md").then(function (y) { return y.ok ? y.text() : ""; }).catch(function () { return ""; })
    ]).then(function (s) {
      veri = s[0];
      try { hazirla(s[1]); } catch (e) {
        if (window.console) console.error(e);
        hata("Sayfa çizilemedi: " + (e && e.message ? e.message : e));
      }
    }, function () { hata("Sayfa verisi yüklenemedi. Sayfayı \"make karar-sayfasi\" komutuyla açın."); });
  }
})();
