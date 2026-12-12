package entegrator

import (
	"context"
	"strings"
)

// e-Defter dosyalarını entegratörden çekme (#1167): genişleme noktası.
//
// Ofisler e-defteri entegratörde imzalayıp GİB'e gönderir; yevmiye, kebir
// ve beratlar entegratörde durur. Bazı entegratörler (QNB eFinans, EDM) bu
// dosyaları web servisle de verir, ama bu paketteki istemciler yalnız
// fatura okur ve e-defter operasyonlarının adları ve imzaları
// doğrulanmadı. Bilinmeyen bir operasyonu çağırmak yerine burada yalnız
// arayüz ve yetenek bayrağı var: hiçbir entegratör bugün LedgerFetch
// desteklemiyor, bu yüzden "Entegratörden çek" düğmesi görünmez ve ofis
// dosyaları entegratörden indirip Defterler sayfasına bırakır.
//
// Bir entegratörü açmak için gerekenler (PR açıklamasında da yazılı):
//   - entegratörün e-defter web servisi belgeleri (WSDL / REST tanımı),
//     yevmiye / kebir / berat indirme operasyonlarının adı ve parametreleri;
//   - e-defter servisine yetkili bir test kullanıcısı (fatura kullanıcısı
//     e-defter servisine erişemeyebilir) ve test ortamı adresi;
//   - dönen paketin biçimi (imzalı ZIP mi, tek tek XML mi).
// Sonra entegratörün istemcisi LedgerFetcher'ı uygular, ledgerFetchers'a
// eklenir ve kataloğunda LedgerFetch true olur; çekilen dosyalar ledgers
// modülünün içe aktarma yolundan (VKN ve dönem denetimi, sha256 tekilliği)
// geçer.

// LedgerFile is one e-defter file an integrator sends.
type LedgerFile struct {
	Name string
	Data []byte
}

// LedgerFetcher fetches the e-defter files (yevmiye, kebir, berats) of one
// period (YYYY-MM) of the connection's taxpayer.
type LedgerFetcher interface {
	FetchLedgers(ctx context.Context, conn Credentials, period string) ([]LedgerFile, error)
}

// ledgerFetchers: integrator id → fetcher. Empty until an integrator's
// e-defter service is verified against its test system.
var ledgerFetchers = map[string]LedgerFetcher{}

// LedgerFetcherFor returns the fetcher of an integrator.
func LedgerFetcherFor(integratorID string) (LedgerFetcher, bool) {
	f, ok := ledgerFetchers[integratorID]
	return f, ok
}

// SupportsLedgerFetch reports whether the source system of a connection
// ("entegrator_<id>" or the bare id) can fetch e-defter files.
func SupportsLedgerFetch(sourceSystem string) bool {
	id := strings.TrimPrefix(sourceSystem, SourcePrefix)
	_, ok := ledgerFetchers[id]
	return ok
}
