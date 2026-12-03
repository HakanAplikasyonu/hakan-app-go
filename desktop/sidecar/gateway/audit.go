package gateway

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// maxAudit günlük dosyasının üst sınırı; dolunca eski dosya .1 olur.
const maxAudit = 2 << 20

// AuditFile her isteği gateway-audit.jsonl dosyasına ekler (yalnız kullanıcı
// okur). Kim, hangi işlem, ne zaman, sonuç kodu; veri yazılmaz.
func AuditFile(dir string) func(AuditEntry) {
	path := filepath.Join(dir, "gateway-audit.jsonl")
	var mu sync.Mutex
	return func(a AuditEntry) {
		mu.Lock()
		defer mu.Unlock()
		if st, err := os.Stat(path); err == nil && st.Size() > maxAudit {
			_ = os.Rename(path, path+".1")
		}
		line, err := json.Marshal(a)
		if err != nil {
			return
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			_, err = f.Write(append(line, '\n'))
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			slog.Warn("ara katman günlüğü yazılamadı", "err", err)
		}
	}
}
