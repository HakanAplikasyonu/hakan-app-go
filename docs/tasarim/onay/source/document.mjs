// PDF'i üretir: node document.mjs (vite 1431'de açık, images/ dolu olmalı).
import {createRequire} from 'node:module';
import {readFileSync, writeFileSync} from 'node:fs';
import path from 'node:path';
const dir = import.meta.dirname;
const {chromium} = createRequire(path.resolve(dir, '../../../../e2e/package.json'))('playwright');
const NAME = 'HAKAN masaüstü ve Luca geçmişi, onay taslağı';
const T = {y: 'Yapılır', s: 'Şartlı', h: 'Yapılmaz', c: 'Canlıda bakılacak', v: 'Kodda var', o: 'Öneri'};
const t = (k, x) => `<span class="t ${k}">${x ?? T[k]}</span>`;
const shot = (n, cap, marks = [], tag = '') => `<figure><div class="shot"><img src="images/${n}.png">${marks.map(([x, y], i) => `<span class="mark" style="left:${x}%;top:${y}%">${i + 1}</span>`).join('')}</div><figcaption>${tag ? t(tag) : ''}${cap}</figcaption></figure>`;
const table = (head, rows, w = []) => `<table><thead><tr>${head.map((h, i) => `<th${w[i] ? ` style="width:${w[i]}"` : ''}>${h}</th>`).join('')}</tr></thead><tbody>${rows.map((r) => `<tr>${r.map((c) => `<td>${c}</td>`).join('')}</tr>`).join('')}</tbody></table>`;
const pages = [];
const P = (sec, title, body) => pages.push(`<section class="p"><div><div class="sec">${sec}</div><h2>${title}</h2></div>${body}<div class="foot"><span>${NAME}</span><span>${pages.length + 2}</span></div></section>`);
const flow = (title, result, steps) => `<div class="flow"><h3>${title}</h3><ol>${steps.map(([a, b, you]) => `<li${you ? ' data-you' : ''}><b>${a}</b>${b}</li>`).join('')}</ol><p>${result}</p></div>`;

// A
P('A. Karar özeti', 'Uygulama sıradaki işi söylesin, Luca’daki geçmiş HAKAN’a gelsin', `
<p class="lead">Masaüstü uygulamasının menüsü düzeldi, fakat kullanıcı hâlâ işini kendi arıyor. İki öneri var: açılışta tek bir sıradaki iş göstermek ve Luca’daki geçmiş yılları ay ay, mizanla doğrulayarak almak.</p>
<div class="two"><div class="box"><h3>Ne öneriyoruz</h3><ul><li>Özet üç iş üzerine kurulur: belge ver, Luca’ya aktar, Luca’dan al.</li><li>Her iş baştan sona tek akıştır; ekranlar arasında dolaşılmaz.</li><li>Geçmiş, açık Luca oturumundan yalnız okunarak alınır.</li><li>Bir ay, fişlerin toplamı aynı ayın mizanıyla tutarsa “tamam” olur.</li></ul></div>
<div class="box"><h3>Ne kadar sürer</h3><div class="two" style="gap:3mm"><div><div class="num">20 dk</div><p>1 mükellef, 3 yıl</p></div><div><div class="num">2 gece</div><p>50 mükellef, 3 yıl</p></div></div><p>Tahmindir, hesabı C bölümünde. Yazılımı beş aşamadır ve ilk üçü geçmişi kullanılır hâle getirir.</p></div></div>
<h3>En büyük risk</h3><p>Luca’nın ekranları ve rapor biçimleri haber verilmeden değişebilir. Bu yüzden beklenmeyen bir yanıt gelince iş durur ve o ay boş sayılmaz. İkinci risk hukukidir: Luca’nın kullanım şartlarının otomatik okumaya izin verip vermediği avukata sorulmalıdır.</p>
<h3>Sizden beklenen</h3><p>E bölümünde 12 karar var. Aşağıdaki dördü diğerlerini bekletiyor:</p>
<table><tbody><tr><td style="width:12mm"><b>1</b></td><td>Özet ekranının sıradaki iş ve üç ana iş üzerine kurulması</td></tr><tr><td><b>4</b></td><td>Geçmiş fişlerin ayrı yerde, salt okunur durması</td></tr><tr><td><b>5</b></td><td>Yöntem: açık oturumdan okuma, yedeği kullanıcının dosya yüklemesi</td></tr><tr><td><b>8</b></td><td>Avukata sorulacakların gönderilmesi</td></tr></tbody></table>
<h3>Etiketler</h3><p>${t('y')} ${t('s')} ${t('h')} ${t('c')} fizibilite kararıdır. ${t('v')} ekranın bugünkü kodda çalıştığını, ${t('o')} yalnız taslak olduğunu söyler. Bütün firma, kişi ve tutarlar uydurmadır.</p>`);

// B
P('B. Ekran taslakları', 'Üç iş, üç akış', `
<p class="lead">Kullanıcı ne yapmak istiyor, sonunda neye ulaşıyor, en az kaç adımda? Mavi adımlar kullanıcının, açık renkli adımlar HAKAN’ındır.</p>
<div class="key"><span><i data-you></i>Siz yaparsınız</span><span><i></i>HAKAN yapar</span></div>
${flow('1. Belge vermek', '<b>Sonuç:</b> Belge mükellefin dosyasında. Klasör izleniyorsa kullanıcının hiç adımı yoktur.', [['Bırakın', 'Dosyayı pencereye sürükleyin', 1], ['Onaylayın', 'Mükellef ve dönem önerilir', 1], ['Gönderir', 'Aynı dosyayı ikinci kez göndermez'], ['Gösterir', 'Gönderildi ya da neden gitmediği']])}
${flow('2. Fişleri Luca’ya aktarmak', '<b>Sonuç:</b> Fişler Luca’nın Fiş Listesi’nde görülmüş. Görülmediyse “bitti” denmez.', [['Haber verir', 'Web’de onaylanan iş Özet’e düşer'], ['Gözden geçirin', 'Firma, dönem, fiş sayısı, toplam', 1], ['Kodu yazın', 'Yalnız Luca isterse', 1], ['Aktarır', 'Adım adım görünür'], ['Kanıtlar', 'Fişi Luca’da bulur']])}
${flow('3. Luca’daki geçmişi almak', '<b>Sonuç:</b> Seçilen yıllar HAKAN’da, her ay mizanla karşılaştırılmış. Fark varsa hesap hesap görünür.', [['Seçin', 'Mükellef ve yıllar', 1], ['Bir aya bakın', 'Örnek ay, mizanla yan yana', 1], ['Alır', 'Ay ay, kaldığı yerden sürer'], ['Farkı gösterir', 'Yalnız tutmayan ay için'], ['Güncel tutar', 'Değişen ayı yeniden alır']])}
<h3>Her akışta aynı kurallar</h3><ul><li>Her ekranda tek ana düğme vardır.</li><li>Takılan adım üç şey söyler: ne oldu, kayda bir şey oldu mu, şimdi ne yapmalı.</li><li>Luca girişi, yalnız Luca gereken işi seçince istenir.</li></ul>`);

P('B. Ekran taslakları', 'Eski yerinden yeni yerine', `
<p>Sol sütun beta 16’dan önceki düzendir. Hiçbir özellik kaybolmuyor; son sütun bugünkü koda göre durumu gösterir.</p>
${table(['Özellik', 'Eski yeri', 'Yeni yeri', 'Durum'], [
['Ne yapacağım, ne bitti', 'Yok', 'Özet', t('v') + ' ' + t('o', 'Sıradaki iş öneri')],
['Luca işleri ve adımları', 'Ofis paneli sayfası', 'Aktarımlar, Luca’ya giden', t('v')],
['Luca’daki geçmişi alma', 'Yok', 'Aktarımlar, Luca’dan gelen', t('o')],
['İzlenen klasörler', 'Klasörler', 'Belgeler', t('v')],
['Gönderilen belgeler', 'Geçmiş', 'Belgeler', t('v')],
['Ofis paneli', 'Ofis paneli içindeki düğme', 'HAKAN Web', t('v')],
['Web’e ikinci giriş', 'Panel açılınca sorulur', 'Kalkar: tek giriş', t('o')],
['Luca giriş bilgisi', 'Ayarlar', 'Bağlantılar, Luca', t('v')],
['Luca penceresini aç, kapat', 'Ofis paneli', 'Bağlantılar, Luca', t('v')],
['SGK girişi', 'Ayarlar', 'Bağlantılar, SGK', t('v')],
['Zirve, Logo, Mikro', 'Ayarlar, muhasebe programı', 'Bağlantılar', t('v')],
['Aktarım klasörü', 'Ayarlar, muhasebe programı', 'Bağlantılar, ilgili program', t('v')],
['Görünüm, dil, başlangıç, güncelleme', 'Ayarlar', 'Ayarlar', t('v')],
['İzinler', 'Yok', 'Ayarlar, İzinler', t('v')],
['Menü sırası ve gizleme', 'Yok', 'Ayarlar, Menü ve düzen', t('v') + ' ' + t('o', 'Hesapta saklama öneri')],
['Sorunlar', 'Ayrı sayfa', 'Sorunun olduğu yer ve menüdeki sayı', t('v')],
['Ekran tanıtma, kayıt gönderme', 'Ofis paneli', 'Yardım ve destek', t('v')],
['Düğme düğme gösterim', 'Yok', 'Neler yapabiliyorum?', t('v')]], ['48mm', '43mm', '48mm'])}`);

P('B. Ekran taslakları', 'İlk kurulum', `<p>Üç adım var ve soldaki taç adımlarla doluyor. Yalnız seçilen iş kurulur; Luca, SGK ve şifre kasası seçilmedikçe açılmaz.</p>
<div class="two">${shot('k1', '<b>1. Giriş.</b> Web’deki hesapla girilir. Yanlışsa neden olmadığı alanın üstünde yazar.', [], 'v')}${shot('k2', '<b>2. Bu bilgisayarın adı.</b> Ofis hangi bilgisayarın ne gönderdiğini bu adla görür. Birden çok ofis varsa burada seçilir.', [], 'v')}</div>
${shot('k3', '<b>3. Başlangıç.</b> Önce iki sistem izni, sonra “Ne yapmak istiyorsunuz?” (1). Kararsız kalan “Önce bir bakayım” (2) ile hiçbir şey kurmadan geçer.', [[85, 19], [95, 77]], 'v')}
<div class="box"><h3>Öneri: seçenekler üç işle aynı adı taşısın</h3><p>Bugünkü “Klasördeki faturaları gönder / Fişleri Luca’ya aktar / Borcu yoktur yazısı al” yerine Belge ver, Luca’ya aktar, Luca’dan al. Borcu yoktur yazısı Bağlantılar, SGK’dan kurulur.</p></div>`);

P('B. Ekran taslakları', 'Özet: sıradaki iş', `
${shot('d-summary', 'Kullanıcı tek bir iş görür ve düğmesine basar (1). Bekleyen diğer işler sırayla altındadır (2). Üç ana iş her zaman aynı yerdedir ve kendi durumunu söyler (3). İş takılırsa sıradaki işin yerini o sorun ve çözüm düğmesi alır.', [[43, 30], [34, 42.5], [46, 72]], 'o')}
${shot('d-summary-dark', 'Koyu tema.', [], 'o')}`);
P('B. Ekran taslakları', 'Özet: boş ve düzenleme', `
${shot('d-empty', '<b>Yeni kurulan bilgisayar.</b> Kullanıcı ilk işi seçer, yalnız onun gerekleri sorulur. Kurulmamış iş hata gibi görünmez.', [], 'o')}
${shot('d-edit', '<b>Düzenleme.</b> Kartlar sürüklenir ya da oklarla taşınır (1), gizlenir. Hazır düzen seçilebilir (2). “Sıradaki iş” yerinde kalır. Bağlantı yoksa değişiklik bu bilgisayarda tutulur, sonra eşitlenir.', [[80, 56], [61, 18.6]], 'o')}`);
P('B. Ekran taslakları', 'Özet: bugün kodda olan', `<p>Karşılaştırma için. Bu ekran bağlantıların durumunu iyi anlatıyor, fakat ne yapılacağını söylemiyor. Kristaller yeni düzende de bağlantıları göstermeyi sürdürür.</p>
${shot('summary', 'Kullanıcı bağlantıların ve bugünün sayılarını görür. Sorun çıkınca başlık değişir ve sorun kartı eklenir.', [], 'v')}
<div class="two">${shot('summary-empty', 'Boş durum.', [], 'v')}${shot('summary-dark', 'Koyu tema.', [], 'v')}</div>`);
P('B. Ekran taslakları', 'Aktarımlar ve canlı adımlar', `
${shot('transfers', 'Kullanıcı süren işi adım adım izler (1). Her adım kanıtıyla biter. “Durdur” (2) neyin yapılmış olabileceğini söyler. Biten işler altta, yarım kalanlar ayrı süzülür (3).', [[45, 32], [57, 56], [79, 77.5]], 'v')}
${shot('code', 'Luca güvenlik kodu isterse pencere kendiliğinden açılır. Kodu her zaman kullanıcı yazar; yanlış yazılırsa yeni resim gelir ve iş beklediği yerden sürer.', [], 'v')}`);
P('B. Ekran taslakları', 'Bağlantılar', `
<div class="two">${shot('connections', 'Her program bir kart: hazır, kurulmadı ya da sorun var. Sorunda kartın üstünde tek çözüm düğmesi çıkar.', [], 'v')}${shot('connections-dark', 'Koyu tema.', [], 'v')}</div>
${shot('luca', '<b>Bağlantılar, Luca.</b> Luca ile ilgili her ayar buradadır: nasıl girileceği (1), aktarımı hangi bilgisayarın yapacağı (2), ofis izni (3) ve pencere. Giriş reddedilirse kayıtlı bilgi bir daha denenmez, düzeltmesi istenir.', [[45, 18], [59, 59], [42, 68.6]], 'v')}`);
P('B. Ekran taslakları', 'Belgeler, HAKAN Web, Ayarlar', `
${shot('documents', '<b>Belgeler.</b> Klasör eklenir ya da dosya pencereye bırakılır. Gitmeyen dosya nedeniyle listede kalır ve yeniden denenir.', [], 'v')}
<div class="two">${shot('web', '<b>HAKAN Web.</b> Panel aynı pencerede açılır. Bağlantı yoksa hangi adrese ulaşılamadığı yazar.', [], 'v')}${shot('settings', '<b>Ayarlar.</b> Yalnız uygulamanın kendisi. Program ayarı burada yoktur.', [], 'v')}</div>
<div class="box"><h3>Öneri: web’e tek giriş</h3><p>Masaüstünde girmiş kullanıcı panelde yeniden giriş yapmaz. Sunucu tek kullanımlık, en çok 60 saniye geçerli bir kod verir. Kod adres geçmişinde kalmaz, ikinci kez geçmez ve panele masaüstü yetkisi vermez. Ayrı iş olarak, güvenlik incelemesiyle yapılır.</p></div>`);
P('B. Ekran taslakları', 'Neler yapabiliyorum?', `
${shot('guide', 'Kullanıcı bir ekran seçer ve “Göster” der. Önde bir tarayıcı açılır, düğmelere sırayla gidilir. Luca’da henüz görülmemiş ekran “görmedik” diye yazar, çalışıyor sayılmaz.', [], 'v')}
${shot('live', 'Canlı izleme. Biçim üstte büyük yazar (1). Solda adımlar, sağda beklenen ve görülen (2). Duraklat, sonraki adım ve durdur her adımda çalışır (3). Kaydeden düğmeler yalnız çerçevelenir, basılmaz.', [[29, 5], [62, 20], [23, 95]], 'v')}`);
P('B. Ekran taslakları', 'Luca geçmişini al: seçim ve örnek ay', `
${shot('d-pick', 'Kullanıcı mükellefi ve yılları seçer (1). Yıllar Luca’dan gelir, elle yazılmaz. Çalışma saati ve tahminî süre başlamadan görünür (2). Luca’ya giriş yoksa önce giriş istenir.', [[61, 28], [42, 56]], 'o')}
${shot('d-preview', 'Tek ay okunur ve fişlerle mizan yan yana gösterilir (1). Henüz hiçbir şey kaydedilmedi. Tutmazsa “Doğru” yerine fark ekranı açılır, kalan aylar başlamaz.', [[93.5, 25.5]], 'o')}`);
P('B. Ekran taslakları', 'Luca geçmişini al: ilerleme', `
${shot('d-progress', 'Her kutu bir ay; dolan kutu mizanla tutmuştur (1). Pencere kapatılabilir. Bilgisayar kapanır ya da Luca oturumu düşerse biten aylar yeniden alınmaz, kod gerekirse istenir.', [[96, 36]], 'o')}
${shot('d-list', 'Bütün mükellefler tek listede. Eksik ay, fark ve sonradan değişen ay bakınca seçilir; yanında tek çözüm düğmesi vardır.', [], 'o')}`);
P('B. Ekran taslakları', 'Luca geçmişini al: fark ve değişiklik', `
${shot('d-diff', '<b>Mizanla tutmayan ay.</b> Yalnız farklı hesaplar görünür ve biliniyorsa olası neden yazar. Kullanıcı ayı yeniden alır, Luca’da bakar ya da notla kabul eder.', [], 'o')}
${shot('d-changed', '<b>Kapanmış ayda sonradan değişiklik.</b> Üzerine sessizce yazılmaz; önce ve sonra yan yana gelir. Kullanıcı karar vermezse eski hâli kalır, ay işaretli durur.', [], 'o')}`);
P('B. Ekran taslakları', 'Luca geçmişini al: bitti ve web', `
${shot('d-done', 'Kullanıcı ne alındığını görür ve web’de açar. “Güncel kalsın” açıksa her gece yalnız değişen ay alınır.', [], 'o')}
${shot('d-web', '<b>Web’de aynı bilgi.</b> Mükellefin sayfasında salt okunur “Luca geçmişi” sekmesi. HAKAN’ın kendi gönderdiği fiş işaretlidir, ikinci kez sayılmaz. Hiç alınmamışsa sekme, alımın masaüstünden başladığını söyler.', [], 'o')}`);
P('B. Ekran taslakları', 'Koyu tema', `<p>Kullanılan renkler masaüstü temasından gelir; ay kutuları iki temada da aynı anlamı taşır.</p>
${shot('d-list-dark', 'Aktarımlar, Luca’dan gelen.', [], 'o')}<div class="two">${shot('d-progress-dark', 'İlerleme.', [], 'o')}${shot('transfers-dark', 'Süren aktarım.', [], 'v')}</div>`);

// C
P('C. Fizibilite', 'Yedi veri türü', `<p>“Denendi” 3 ve 4 Aralık 2026’da gerçek Luca’da, yalnız okuyarak görüldü demektir. Denemeler yönetici yetkisi olmayan ve satırlı fişi bulunmayan bir hesapla yapıldı.</p>
${table(['Veri', 'Luca’daki yeri ve biçimi', 'HAKAN’daki karşılığı', 'Eksik olan', 'Karar'], [
['<b>1. Firma ve dönemler</b>', 'Şirket ve dönem seçimi; <code>sirketDonem</code>, <code>donem_getir.jq</code>. Denendi.', 'Mükellef kaydı, Luca eşleştirmesi', 'Yılların saklanması, hesabın görmediği firma için uyarı', t('y')],
['<b>2. Hesap planı ve cariler</b>', '<code>hesap_plani_listesi</code> ve <code>cari_hesap_plani_listesi</code> raporları, Excel. Denendi. Ekran servisi yalnız 100 satır verdiği için rapor kullanılır.', '<code>account_plan_accounts</code>, cari eşleştirmesi', 'Yıl bazında plan; bugün mükellef başına tek plan var', t('y')],
['<b>3. Açılış ve aylık mizan</b>', '<code>mizan</code> raporu, tarih aralıklı Excel. Denendi.', '<code>trial_balance_lines</code>', 'Çok yılı tek işte alma, ay toplamının karşılaştırılması', t('y')],
['<b>4. Fişler ve satırları</b>', 'Fiş Listesi (<code>listFisParametreAction.do</code>) ve tek fişin satırları (<code>fis_detay_listesi.jq</code>) denendi. Toplu yol <code>detay_fis_listesi</code> raporu: çağrıldı, sütunları görülmedi.', 'Yok. Taslak yevmiye farklı iştir', 'Yeni tablolar, toplu rapor okuyucusu, satır sınırının ölçülmesi', t('s') + '<br>' + t('c')],
['<b>5. Muavin ve cari hareketi</b>', '<code>muavin</code> raporu var, sütunları görülmedi.', 'Yok', 'Gerekmiyor: 4’teki satırlardan hesaplanır', t('h', 'Ayrıca alınmaz')],
['<b>6. Bordro sonuçları</b>', 'Bordro Dökümü (<code>raporPersonelSonucAction.do</code>). Ekran bilgisi var, çıktısı gerçek hesapta doğrulanmadı.', 'Bordro dönemleri ve belgeleri', 'Gerçek dosya örneği; çalışan verisi için ayrı hukuki dayanak', t('s') + '<br>' + t('c')],
['<b>7. e-Defter dosyaları</b>', 'Resmî dosyalar ofisin bilgisayarında durur; Luca’dan toplu indirme yolu doğrulanmadı.', '<code>ledger_files</code>: dosya ve özeti', 'İzlenen klasörden alma ve 4’teki fişlerle karşılaştırma', t('s', 'Şartlı: klasörden')]], ['27mm', '52mm', '32mm', '38mm'])}
<h3>Bugün var sayılmayanlar</h3><p>Fiş Yedekle düğmesi haritada tanımlı, fakat çalıştıran görev yok. Mizan ve bordro alma görevleri dönem dönem çalışır; bütün geçmişi tek işte almaz. İşletme defteri tutan mükellefin raporları hiç görülmedi.</p>`);

P('C. Fizibilite', 'Yöntem ve süre', `
${table(['Yöntem', 'Artısı', 'Eksisi', 'Karar'], [
['<b>Açık oturumdan rapor okuma</b><br>Program, kullanıcının Luca oturumunda raporu ister ve dosyayı okur', 'Toplu, ay ay, mizanla aynı kaynaktan. Ekrandaki düğmelere bağlı değil. Yalnız okuma', 'Luca değiştirirse güncelleme ister. Giriş kodu gerekir', t('y', 'Ana yol')],
['<b>Kullanıcının dosya yüklemesi</b><br>Raporu kendi indirir, web’e bırakır', 'Her hesapta çalışır, hukuki belirsizlik az', 'Ay sayısı kadar el işi, yanlış dosya riski', t('y', 'Yedek yol')],
['<b>Ekranda düğmelere basma</b>', 'Kullanıcı izleyebilir', 'En yavaş ve en kırılgan', t('h', 'Geçmiş için hayır')],
['<b>Luca’nın resmî web servisi</b>', 'En sağlam ve en açık dayanak', 'Fiş okumaya izin verip vermediğini ve koşullarını bilmiyoruz', t('c', 'Luca’ya sorulacak')]], ['52mm', '43mm', '43mm'])}
<p>İki yol aynı okuyucuyu kullanır: kullanıcının yüklediği Excel ile programın aldığı Excel aynı kontrollerden geçer.</p>
<h3>Süre ve hacim tahmini</h3><p>Ölçüm yoktur. Bir ay için iki rapor gerekir: mizan ve satırlı fişler. Rapor başına hazırlama ve indirme 14 saniye, aylar arasında 5 saniye bekleme sayıldı: <b>14 + 14 + 5 = 33 saniye.</b></p>
${table(['', '<span>1 mükellef, 3 yıl</span>', '50 mükellef, 3 yıl'], [['Ay', '36', '1.800'], ['Süre', '36 × 33 sn = yaklaşık 20 dakika', '1.800 × 33 sn = yaklaşık 16,5 saat, 20.00 ile 07.00 arasında 2 gece'], ['Fiş satırı (ayda 65 fiş, fiş başına 4,2 satır)', 'yaklaşık 9.800', 'yaklaşık 490.000'], ['Veritabanı (satır başına 400 bayt, dizinlerle)', 'yaklaşık 4 MB', 'yaklaşık 200 MB'], ['Luca’ya istek (rapor başına 3 ile 6)', '220 ile 430', '10.800 ile 21.600']], ['62mm', '47mm'])}
<p>Rapor iki katı uzun sürerse 50 mükellef 3 ile 4 gece ister. İlk gerçek denemede rapor süresi ölçülür ve bu tablo düzeltilir. Luca’nın günlük istek sınırı olup olmadığı bilinmiyor.</p>`);

P('C. Fizibilite', 'Veri modeli', `<p class="lead">Geçmiş fiş, HAKAN’ın hazırladığı taslaktan ayrı durur. Aynı tabloya bir işaret eklemek, geçmiş bir fişin yanlışlıkla Luca’ya gönderilmesine yol açabilir.</p>
${table(['Yeni kayıt', 'Ne tutar', 'Tekrarı önleyen kural'], [
['<code>luca_history_years</code>', 'Mükellef, Luca dönemi, sınıf, güncel tutulsun mu', 'Mükellef ve dönem başına bir'],
['<code>luca_history_months</code>', 'Ay, durum (sırada, alınıyor, tamam, fark, değişti), fiş ve mizan toplamı, kaynak dosyanın parmak izi', 'Yıl ve ay başına bir'],
['<code>luca_vouchers</code>', 'Fiş no, tarih, tür, açıklama, Luca’daki kimliği, sürümü, varsa HAKAN’daki fişi', 'Mükellef, dönem ve Luca kimliği başına bir geçerli sürüm'],
['<code>luca_voucher_lines</code>', 'Hesap kodu, açıklama, borç, alacak, belge no', 'Fiş ve satır sırası başına bir']], ['43mm', '78mm'])}
<div class="two"><div class="box"><h3>Var olanlarla ilişkisi</h3><ul><li>Mizan: bugünkü <code>trial_balance_lines</code> kullanılır, ikincisi açılmaz.</li><li>Hesap planı: bugünkü tablo kullanılır, yıl bilgisi eklenir.</li><li><code>journal_drafts</code> taslaktır; geçmişten hiçbir satır oraya yazılmaz.</li></ul></div>
<div class="box"><h3>Geri dönmez kuralı</h3><ul><li>Aktarım dosyası yalnız <code>journal_drafts</code> okur; geçmiş tablolarını okuyan bir yazma yolu yoktur.</li><li>HAKAN’ın gönderdiği fiş geri gelince belge kimliğiyle eşleşir, yeni fiş sayılmaz.</li><li>İkisi de otomatik testle korunur.</li></ul></div></div>
<h3>Bir ayın hayatı</h3>
<div class="flow" style="border:0;padding:0"><ol><li><b>Sırada</b>Seçildi, henüz okunmadı</li><li><b>Alınıyor</b>Önce fişler, sonra mizan</li><li><b>Tamam</b>Toplam ve her hesap tutuyor</li><li><b>Fark</b>Hesap hesap gösterilir</li><li><b>Değişti</b>Sonradan oynanmış, karar bekler</li></ol></div>
<p>Mizan fişlerden hemen sonra okunur. Tutmazsa alım sırasında Luca’da kayıt değişmiş olabilir; ay bir kez baştan alınır, yine tutmazsa “fark” olur. Yarıda kalan ayın satırları görünür hâle gelmez; ay tek işlemde kaydedilir.</p>
<h3>Kişisel veri</h3><p>Fiş açıklamasında kişi adı olabilir. Geçmiş yalnız ofisin yetkili kullanıcılarına açıktır ve mükellef uygulamasında görünmez. Yapay zekâya gönderim için bugünkü maskeleme ve ofis izni geçerlidir.</p>`);

P('C. Fizibilite', 'Hatalar ve davranış', `${table(['Olay', 'Nasıl anlaşılır', 'Ne yapılır', 'Kayda etkisi'], [
['<b>Luca oturumu düşer</b>', 'Servis 200 ile “oturum yok”, ekran giriş sayfasına yönlendirme döner. Gerçek Luca’da görüldü', 'Kayıtlı hesapla girilir, kod gerekirse istenir, aynı aydan sürer', 'Yok'],
['<b>Yarım ya da boş dosya</b>', 'Son satır, sütun başlıkları ve toplam denetlenir', 'Üç kez denenir, sonra ay işaretlenir', 'Yok; ay boş sayılmaz'],
['<b>Yanlış firma ya da dönem</b>', 'Her dosyadan önce ve sonra firma, dönem ve vergi no okunur', 'Hemen durur, kullanıcıya söylenir', 'Dosya atılır'],
['<b>Dengesiz fiş</b>', 'Borç ve alacak toplamı eşit değil', 'Olduğu gibi alınır ve işaretlenir', 'Ay “fark” olur'],
['<b>Mizanla tutmayan ay</b>', 'Hesap hesap karşılaştırma', 'Fark ekranı', 'Ay “tamam” olmaz'],
['<b>Sonradan değişen ay</b>', 'Gece aylık mizan toplamı farklı', 'Yalnız o ay yeniden okunur. Kapalı ayda kullanıcıya sorulur', 'Eski sürüm saklanır'],
['<b>Luca ekranı değişti</b>', 'Beklenen sütun ya da alan yok', 'Bütün alımlar durur, ekibe haber gider', 'Yok'],
['<b>Yetki yok</b>', '“Yalnız Admin”, “Erişim engellendi” sayfaları tanınır', 'Hangi yetkinin gerektiği söylenir, yedek yol önerilir', 'Yok'],
['<b>Bilgisayar kapandı</b>', 'Ay durumu sunucudadır', 'Açılınca sıradaki aydan sürer. Başka bilgisayar da sürdürebilir', 'Yok'],
['<b>Aynı dosya iki kez</b>', 'Dosyanın parmak izi ve fiş kimliği', 'Yeni kayıt açılmaz', 'Yok']], ['34mm', '50mm', '55mm'])}
<h3>Luca’yı yormamak</h3><p>Bir bilgisayardan tek sekme, sıralı istek, aylar arasında en az 5 saniye. Luca yavaşlar ya da art arda iki kez hata verirse bekleme iki katına çıkar. Kullanıcı Luca’da elle çalışırken alım duraklar.</p>
<h3>Oturumun uzatılması</h3><p>Luca işlem yapılmayınca yaklaşık 30 dakikada oturumu kapatır ve iki dakika önce uyarır. Program bu uyarıyı onaylar ve oturumu girişten sonra en çok 10 saat uzatır. Gece alımı için bu yeterlidir; gerçek hesapta uzun denemesi yapılmadı.</p>`);

P('C. Fizibilite', 'Hukuk, KVKK ve diğer işler', `
<p>Bu sayfa hukuki görüş değildir; avukata gidecek soruları toplar.</p>
<h3>Avukata sorulacaklar</h3><ol><li>Luca’nın kullanım sözleşmesi, müşterinin kendi verisini kendi oturumuyla otomatik okumasına izin veriyor mu? Yasak varsa kapsamı nedir?</li><li>Ofis veri sorumlusu, HAKAN veri işleyen sayılınca bugünkü sözleşme metni geçmiş yılları kapsıyor mu?</li><li>Geçmiş veri için mükellefin ayrıca onayı gerekir mi, bilgilendirme yeter mi? Ofis geçişindeki onay akışı (#8) burada da kullanılabilir mi?</li><li>Geçmiş fişler ne kadar süre saklanabilir? Defter saklama süreleri HAKAN’daki kopya için de geçerli mi?</li><li>Çalışanların bordro geçmişi için hukuki dayanak ve saklama süresi nedir?</li><li>Mükellef ofisten ayrılınca kopya silinir mi, yeni ofise geçer mi?</li></ol>
<div class="two"><div class="box"><h3>Bizim koyacağımız sınırlar</h3><ul><li>Yalnız seçilen mükellef ve yıllar alınır.</li><li>Luca’daki şifreler okunmaz.</li><li>Kimin, ne zaman, neyi aldığı kayıtlıdır.</li><li>Mükellefin geçmişi tek işlemle silinebilir.</li><li>Yanıt gelene dek yalnız deneme firması alınır.</li></ul></div>
<div class="box"><h3>Yapılmayacaklar</h3><ul><li>Güvenlik kodunu otomatik çözmek</li><li>Luca’da kaydeden, silen ya da değiştiren düğmeye basmak</li><li>Kullanıcının görmediği firmaya erişmeye çalışmak</li><li>Rakip programın kodunu kullanmak</li></ul></div></div>
<h3>Diğer işlere etkisi</h3>
${table(['İş', 'Etkisi', 'Sıra'], [
['Anlık haberleşme (<b>#1034</b>)', 'Ay tamamlandıkça web’deki çizelge anında dolar. Mesajda yalnız “ay değişti” gider; ad ve tutar gitmez', 'Beklemez. Yoksa sayfa 15 saniyede bir yeniler'],
['Şifre kasası (<b>#1033</b>)', '“Luca’dan al” da kayıtlı Luca girişi ister. Kasa yalnız bu iş seçilince açılır, kurulumda sorulmaz', 'Kural hazır, yeni iş ona uyar'],
['Adım motoru ve gösterim (<b>#1031, #1036</b>)', 'Geçmiş alımı da aynı adım listesinde görünür; “Kontrol” biçiminde denenebilir', 'Var olanı kullanır'],
['Mükellef kartı (<b>#952</b>)', 'Cari raporundaki vergi no ve iletişim bilgisi kart için de kullanılabilir', 'Ayrı karar']], ['45mm', '82mm'])}`);

// D
const G = [['1. Yıllar, hesap planı', 0, 14], ['2. Aylık mizan, ay çizelgesi', 14, 16], ['3. Fişler ve mizanla kanıt', 30, 28], ['4. Güncel tutma, değişiklik', 58, 18], ['5. Bordro ve e-Defter', 76, 20], ['Özet: sıradaki iş ve üç iş', 0, 22, 1], ['Düzenin hesapta saklanması', 22, 14, 1], ['Web’e tek giriş', 36, 18, 1]];
P('D. Plan', 'Aşamalar', `<p class="lead">Her aşama tek başına işe yarar ve ayrı yayımlanır. Alt alta iki sıra birbirini beklemez.</p>
<div class="gantt">${G.map(([a, x, w, d]) => `<div>${a}<span><i${d ? ' data-w' : ''} style="left:${x}%;width:${w}%"></i></span></div>`).join('')}</div>
<p>Çubuklar sırayı ve göreli büyüklüğü gösterir, tarih değildir. Parlak mavi Luca geçmişi, koyu mavi uygulama akışıdır.</p>
${table(['Aşama', 'Bitince ne var', 'Büyüklük', 'Neyi bekler'], [
['1. Yıllar, hesap planı', 'Mükellefin Luca’daki yılları ve doğru hesap kodları', 'Küçük', 'Karar 4 ve 5'],
['2. Aylık mizan', 'Bütün yılların mizanı, ay çizelgesi, web sekmesi', 'Orta', '1'],
['3. Fişler', 'Geçmiş yevmiye, fark ekranı, geri göndermeme testi', 'Büyük', '2, canlıda satırlı fiş örneği, karar 8'],
['4. Güncel tutma', 'Gece denetimi, değişen ayın karşılaştırması', 'Orta', '3'],
['5. Bordro ve e-Defter', 'Geçmiş bordro, resmî defterle karşılaştırma', 'Orta', '3, hukuk yanıtı'],
['Özet', 'Sıradaki iş, üç iş, boş durum', 'Orta', 'Karar 1'],
['Düzen', 'Aynı düzen her bilgisayarda', 'Küçük', 'Karar 10'],
['Web’e tek giriş', 'Panelde ikinci giriş kalkar', 'Orta', 'Karar 11, güvenlik incelemesi']], ['38mm', '66mm', '20mm'])}
<h3>İlk hafta</h3><ol><li>Satırlı fişi olan bir deneme firmasında toplu fiş raporu denenir, sütunlar ve süre ölçülür.</li><li>Sonuç bu belgedeki süre tablosuna ve 4. satırdaki karara işlenir.</li><li>Rapor beklenen satırları vermezse fişler tek tek okunur. O durumda ortalama bir ay 65 ek istek ister ve alım birkaç kat uzar; karar yeniden sorulur.</li></ol>`);

// E
const K = [
['Özet, sıradaki iş ve üç ana iş üzerine kurulsun', 'Bağlantı durumu altta ve menüde kalır.'],
['Luca’dan alma ayrı menü olmasın', 'Aktarımlar içinde “Luca’ya giden” ve “Luca’dan gelen” olarak durur.'],
['Ay, mizanla tutmadan “tamam” sayılmasın', 'Farkla kabul yalnız kullanıcının notuyla olur.'],
['Geçmiş fişler ayrı ve salt okunur dursun', 'Hiçbir yoldan Luca’ya geri gönderilemez.'],
['Ana yol açık oturumdan rapor, yedek yol dosya yükleme', 'Luca’ya resmî web servisi ayrıca sorulur.'],
['Varsayılan çalışma saati 20.00 ile 07.00', 'Kullanıcı değiştirebilir ya da hemen başlatabilir.'],
['Muavin ayrıca alınmasın', 'Cari ekstresi fiş satırlarından hesaplanır.'],
['Hukuk soruları avukata gönderilsin', 'Yanıt gelene dek yalnız deneme firması alınır.'],
['Bordro ve e-Defter sonraya kalsın', 'Önce mizan ve fişler.'],
['Menü ve Özet düzeni hesapta saklansın', 'Klasör ve başlangıç ayarı bilgisayarda kalır.'],
['Web’e tek giriş ayrı iş olsun', 'Tek kullanımlık kod, 60 saniye, güvenlik incelemesi.'],
['İşletme defteri tutanlar ilk sürümde yalnız hesap özeti alsın', 'Raporları görülünce genişletilir.']];
const card = ([a, b], i) => `<div class="k"><b>${i}</b><div><strong>${a}</strong><p>${b}</p></div><div class="ch"><span><i></i>Onay</span><span><i></i>Değişsin</span><span><i></i>Hayır</span><u></u></div></div>`;
P('E. Onay', 'Kararlar', `<p>Her satırda birini işaretleyin, çizgiye notunuzu yazın. GitHub’da “1 onay, 5 değişsin: …” diye yanıtlamak da yeterli.</p><div>${K.map((k, i) => card(k, i + 1)).join('')}</div>`);
P('E. Onay', 'Gerçek Luca’da bakılacaklar', `<p>Hepsi yalnız okumadır. Güvenlik kodunu siz yazarsınız.</p>
${table(['', 'Bakılacak', 'Neden'], [
['<i class="sq"></i>', 'Satırlı fişi olan firmada <code>detay_fis_listesi</code> sütunları ve satır sınırı', 'Fişlerin toplu alınıp alınamayacağı buna bağlı'],
['<i class="sq"></i>', 'Bir aylık mizan ve fiş raporunun süresi', 'Süre tahmini ölçüme döner'],
['<i class="sq"></i>', 'Kapalı ve kesinleşmiş dönemde raporun açılması', 'Geçmiş yıllar çoğunlukla kapalıdır'],
['<i class="sq"></i>', 'Firma listesi hesabın bütün firmalarını veriyor mu', 'Eksik mükellef sessizce atlanmamalı'],
['<i class="sq"></i>', 'İşletme defteri tutan firmanın raporları', 'Karar 12'],
['<i class="sq"></i>', 'Bordro Dökümü çıktısı', 'Aşama 5'],
['<i class="sq"></i>', '30 dakikadan uzun açık kalan oturum', 'Gece alımı buna dayanır'],
['<i class="sq"></i>', 'Yönetici hesabıyla ekran ve rapor farkları', 'Denemeler sınırlı hesapla yapıldı']], ['7mm', '92mm'])}
<div class="two" style="margin-top:auto"><div class="box"><h3>Furkan Meclis</h3><p>Tarih ve imza</p><div style="height:12mm"></div></div><div class="box"><h3>Oğuz Bey</h3><p>Tarih ve imza</p><div style="height:12mm"></div></div></div>`);

const logo = 'data:image/svg+xml;base64,' + readFileSync(path.resolve(dir, '../../../brand/icons/logo-mark-brand.svg')).toString('base64');
const cover = `<section class="p cover"><div style="display:grid;gap:7mm"><h1>Masaüstü ve Luca geçmişi</h1><p>Ekran taslakları, fizibilite ve onay bekleyen kararlar. Onaydan önce uygulama kodu yazılmaz.</p></div><img src="${logo}"><span class="date">4 Aralık 2026</span></section>`;
const html = `<!doctype html><html lang="tr"><meta charset="utf-8"><title>${NAME}</title><link rel="stylesheet" href="document.css"><style>.sq{display:inline-block;width:3.4mm;height:3.4mm;border:.35mm solid #102290;border-radius:.7mm}</style><body>${cover}${pages.join('')}</body></html>`;
writeFileSync(path.join(dir, 'document.html'), html);
const browser = await chromium.launch();
const page = await browser.newPage();
const face = (family, file, range) => `@font-face{font-family:'${family}';font-weight:100 900;src:url(data:font/woff2;base64,${readFileSync(path.resolve(dir, '../../../../desktop/ui-react/public/fonts', file + '-wght-normal.woff2')).toString('base64')}) format('woff2');unicode-range:${range}}`;
const LATIN = 'U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+2000-206F,U+20AC,U+2122,U+2212,U+2215';
const fonts = [['Inter', 'inter'], ['Inter Tight', 'inter-tight'], ['JetBrains Mono', 'jetbrains-mono']].flatMap(([f, n]) => [face(f, n + '-latin-ext', 'U+0100-0130,U+0132-0151,U+0154-02BA,U+1E00-1E9F,U+20A0-20AB,U+20AD-20C0'), face(f, n + '-latin', LATIN)]).join('');
await page.goto('file://' + path.join(dir, 'document.html'), {waitUntil: 'networkidle'});
await page.addStyleTag({content: fonts});
await page.evaluate(() => Promise.all([...document.fonts].map((f) => f.load())).then(() => document.fonts.ready));
// Sığmayan sayfada görseller daralır, açıklama yanına geçer; bol yer varsa tablo büyür.
await page.evaluate(() => {
  for (const p of document.querySelectorAll('.p:not(.cover)')) {
    const room = () => p.querySelector('.foot').getBoundingClientRect().top - Math.max(...[...p.children].filter((c) => !c.classList.contains('foot')).map((c) => c.getBoundingClientRect().bottom));
    const figures = [...p.children].filter((c) => c.tagName === 'FIGURE');
    for (let w = 76; room() < 18 && w > 52 && figures.length; w--) for (const f of figures) { f.classList.add('side'); f.style.gridTemplateColumns = `${w}% 1fr`; }
    if (room() > 110) { p.classList.add('roomy'); if (room() < 18) p.classList.remove('roomy'); }
  }
});
// Taşan sayfa ya da tablo varsa söyle.
const bad = await page.evaluate(() => [...document.querySelectorAll('.p:not(.cover)')].map((p, i) => {
  const r = p.getBoundingClientRect(), f = p.querySelector('.foot').getBoundingClientRect();
  const end = Math.max(...[...p.children].filter((c) => !c.classList.contains('foot')).map((c) => c.getBoundingClientRect().bottom));
  const wide = [...p.querySelectorAll('*')].some((c) => c.getBoundingClientRect().right > r.right - 60 + 2 && !c.closest('.shot'));
  return `${i + 2}: boş ${Math.round((f.top - end) / 3.78)} mm${wide ? ' GENİŞ' : ''}`;
}));
console.log(bad.join('\n'));
await page.pdf({path: path.resolve(dir, '../HAKAN-Masaustu-ve-Luca-Gecmis-Taslak.pdf'), width: '210mm', height: '297mm', printBackground: true, preferCSSPageSize: true});
await browser.close();
