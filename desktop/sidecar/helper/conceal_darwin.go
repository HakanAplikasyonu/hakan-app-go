package helper

import (
	"bufio"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
)

// concealScript uygulamayı gizli tutar; kendiliğinden öne çıkınca yeniden gizler
// ve bir satır yazar. Uygulama kapanınca biter. Yalnız AppKit kullanır, sistem
// izni istemez.
const concealScript = `ObjC.import("AppKit");ObjC.import("stdio");
var a=$.NSRunningApplication.runningApplicationWithProcessIdentifier(%d),first=true;
while(!a.isNil()&&!a.terminated){
if(!a.hidden){a.hide;if(!first){$.puts("raised");$.fflush($.__stdoutp)}first=false}
$.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(0.04))}`

const revealScript = `ObjC.import("AppKit");
var a=$.NSRunningApplication.runningApplicationWithProcessIdentifier(%d);if(!a.isNil()){a.unhide;a.activateWithOptions(3)}`

func platformConceal(pid int, raised func()) func(show bool) {
	cmd := exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", fmt.Sprintf(concealScript, pid))
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		slog.Warn("Luca penceresi gizlenemedi", "err", err)
		return func(bool) {}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for s := bufio.NewScanner(out); s.Scan(); {
			go raised()
		}
		_ = cmd.Wait()
	}()
	var once sync.Once
	return func(show bool) {
		once.Do(func() {
			_ = cmd.Process.Kill()
			<-done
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
