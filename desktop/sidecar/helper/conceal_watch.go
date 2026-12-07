package helper

import (
	"log/slog"
	"sync"
	"time"
)

// Gizleyicinin yeniden başlatılması (#1079). Pencereyi gizli tutan küçük
// yardımcı (macOS'ta osascript) kendiliğinden biterse pencere görünür kalır;
// yardımcı ise onu gizli sanıp bir daha denemez. Tarayıcı açıkken biten
// gizleyici bu yüzden yeniden başlatılır ve günlüğe yazılır.
// concealSettled bu kadar çalışan gizleyici işini yapmış sayılır: sonraki
// bitişte deneme sayısı baştan başlar.
const concealSettled = time.Minute

// keepConcealed run'ı çalıştırır; run kendiliğinden dönerse ve alive doğruysa
// pause sonra yeniden çalıştırır (art arda en çok tries kez). Dönen işlev
// gizlemeyi bırakır ve run bitene kadar bekler. run, stop kapanınca dönmelidir.
func keepConcealed(run func(stop <-chan struct{}) error, alive func() bool, pause time.Duration, tries int) func() {
	quit, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for n := 1; ; n++ {
			began := time.Now()
			err := run(quit)
			select {
			case <-quit:
				return
			default:
			}
			if !alive() {
				return
			}
			if time.Since(began) >= concealSettled {
				n = 1
			}
			if n >= tries {
				slog.Warn("Luca penceresi gizlenemiyor: gizleyici durdu, yeniden denenmeyecek", "deneme", n, "err", err)
				return
			}
			slog.Warn("Luca penceresini gizleyen yardımcı durdu, yeniden başlatılıyor", "deneme", n, "err", err)
			select {
			case <-quit:
				return
			case <-time.After(pause):
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(quit)
			<-done
		})
	}
}
