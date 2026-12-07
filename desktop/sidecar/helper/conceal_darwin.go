package helper

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// concealScript uygulamayı gizli tutar; kendiliğinden öne çıkınca yeniden gizler
// ve bir satır yazar. Uygulama kapanınca biter. Yalnız AppKit kullanır, sistem
// izni istemez.
//
// Yeni başlayan tarayıcı sisteme bir süre sonra kaydolur (ölçüm: 0,2 ile 0,8 sn).
// Betik o ana kadar uygulamayı bulamaz; eskiden hemen bitiyor, pencere görünür
// kalıyordu (#1079). Artık kaydı bekler (ikinci sayı: 0,1 sn'lik deneme sayısı).
//
// "Öne çıktı" satırı dosya tanıtıcısıyla yazılır. Eski hali (fflush(__stdoutp))
// yeni macOS'ta betiği çökertiyordu: pencere ilk öne çıkışında gizleyici ölüyor,
// pencere görünür kalıyordu.
const concealScript = `ObjC.import("AppKit");
var out=$.NSFileHandle.fileHandleWithStandardOutput,line=$("raised\n").dataUsingEncoding($.NSUTF8StringEncoding);
function app(){return $.NSRunningApplication.runningApplicationWithProcessIdentifier(%d)}
function wait(s){$.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(s))}
var a=app(),n=0,was=false;
while(a.isNil()&&n++<%d){wait(0.1);a=app()}
while(!a.isNil()&&!a.terminated){
if(a.hidden){was=true}else{a.hide;if(was){out.writeData(line);was=false}}
wait(0.04)}`

// concealWaits uygulamanın sisteme kaydolması için beklenen deneme sayısı (15 sn).
// Biten gizleyici concealPause sonra, art arda en çok concealTries kez yeniden
// başlatılır.
const (
	concealWaits = 150
	concealPause = time.Second
	concealTries = 5
)

const revealScript = `ObjC.import("AppKit");
var a=$.NSRunningApplication.runningApplicationWithProcessIdentifier(%d);if(!a.isNil()){a.unhide;a.activateWithOptions(3)}`

// runConceal gizleyici betiği çalıştırır; stop kapanınca ya da betik bitince döner.
func runConceal(pid, waits int, raised func(), stop <-chan struct{}) error {
	cmd := exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", fmt.Sprintf(concealScript, pid, waits))
	var problem bytes.Buffer
	cmd.Stderr = &problem
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return err
	}
	ended := make(chan struct{})
	go func() {
		select {
		case <-stop:
			_ = cmd.Process.Kill()
		case <-ended:
		}
	}()
	for s := bufio.NewScanner(out); s.Scan(); {
		go raised()
	}
	err = cmd.Wait()
	close(ended)
	if msg := strings.TrimSpace(problem.String()); msg != "" {
		return errors.New(clip(msg, 200))
	}
	if err == nil {
		return errors.New("tarayıcı sistemde bulunamadı ya da kapandı")
	}
	return err
}

func platformConceal(pid int, raised func()) func(show bool) {
	stop := keepConcealed(
		func(stop <-chan struct{}) error { return runConceal(pid, concealWaits, raised, stop) },
		func() bool { return syscall.Kill(pid, 0) == nil },
		concealPause, concealTries)
	var once sync.Once
	return func(show bool) {
		once.Do(func() {
			stop()
			if show {
				_ = exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", fmt.Sprintf(revealScript, pid)).Run()
			}
		})
	}
}

// openUserBrowser kullanıcının kendi profiliyle aynı tarayıcıyı açar.
func openUserBrowser(execPath, url string) bool {
	i := strings.Index(execPath, ".app/")
	if i < 0 {
		return false
	}
	args := []string{"-n", "-a", execPath[:i+4]}
	if url != "" {
		args = append(args, url)
	}
	return exec.Command("/usr/bin/open", args...).Run() == nil
}
