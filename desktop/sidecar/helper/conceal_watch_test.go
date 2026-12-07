package helper

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// #1079: gizleyici kendiliğinden biterse (macOS'ta tarayıcı sisteme
// kaydolmadan başlatılınca hemen bitiyordu) tarayıcı açıkken yeniden başlar.
func TestConcealRestartsWhileBrowserRuns(t *testing.T) {
	var runs atomic.Int32
	held := make(chan struct{})
	stop := keepConcealed(func(stop <-chan struct{}) error {
		if runs.Add(1) < 3 {
			return errors.New("uygulama bulunamadı")
		}
		close(held)
		<-stop
		return nil
	}, func() bool { return true }, time.Millisecond, 5)
	select {
	case <-held:
	case <-time.After(5 * time.Second):
		t.Fatalf("gizleyici yeniden başlamadı (%d çalışma)", runs.Load())
	}
	stop()
	stop()
	if n := runs.Load(); n != 3 {
		t.Errorf("%d çalışma, beklenen 3", n)
	}
}

// Tarayıcı kapandıysa ya da gizleyici hep hemen bitiyorsa durur.
func TestConcealGivesUp(t *testing.T) {
	var runs atomic.Int32
	run := func(<-chan struct{}) error {
		runs.Add(1)
		return nil
	}
	keepConcealed(run, func() bool { return false }, time.Millisecond, 5)()
	if n := runs.Load(); n != 1 {
		t.Errorf("kapanan tarayıcı için %d çalışma, beklenen 1", n)
	}
	runs.Store(0)
	// stop çağrılmadan da biter: deneme sınırı.
	stop := keepConcealed(run, func() bool { return true }, time.Millisecond, 4)
	for deadline := time.Now().Add(5 * time.Second); runs.Load() < 4 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	stop()
	if n := runs.Load(); n != 4 {
		t.Errorf("%d çalışma, beklenen 4 (deneme sınırı)", n)
	}
}

// Bırakılınca çalışan gizleyici durur ve yeniden başlamaz.
func TestConcealStops(t *testing.T) {
	var runs atomic.Int32
	started := make(chan struct{}, 1)
	stop := keepConcealed(func(stop <-chan struct{}) error {
		runs.Add(1)
		started <- struct{}{}
		<-stop
		return errors.New("durduruldu")
	}, func() bool { return true }, time.Millisecond, 5)
	<-started
	stop()
	time.Sleep(10 * time.Millisecond)
	if n := runs.Load(); n != 1 {
		t.Errorf("%d çalışma, beklenen 1", n)
	}
}
