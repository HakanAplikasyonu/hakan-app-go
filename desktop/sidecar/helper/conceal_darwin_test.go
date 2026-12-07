package helper

import (
	"testing"
	"time"
)

// #1079: betik sisteme henüz kaydolmamış (burada: hiç olmayan) uygulamayı
// hemen bırakmaz, kaydını bekler. Bulamazsa hatasız biter; yeniden başlatma
// keepConcealed'dedir.
func TestConcealScriptWaitsForTheApp(t *testing.T) {
	began := time.Now()
	stop := make(chan struct{})
	defer close(stop)
	err := runConceal(1<<22+12345, 5, func() { t.Error("olmayan uygulama öne çıktı") }, stop)
	if err == nil {
		t.Error("bulunamayan uygulama bildirilmeli")
	}
	if took := time.Since(began); took < 400*time.Millisecond {
		t.Errorf("betik %v sonra bitti: uygulamanın kaydını beklemedi (%v)", took, err)
	}
}
