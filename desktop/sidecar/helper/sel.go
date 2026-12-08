package helper

// Genişletilmiş seçici dili (harita şeması 2, beta.11). Düz CSS seçicisi
// eskisi gibi document.querySelector ile aranır; aşağıdaki eklerden biri
// varsa seçici sayfada küçük bir çözücüyle aranır:
//
//   - "A || B": A bulunmazsa B denenir (birincil / yedek yol).
//   - "#frm3 >> input[name='x']": soldaki parça çerçeve (frame / iframe)
//     öğesidir; arama o çerçevenin belgesinde sürer. Birden çok ">>" iç içe
//     çerçeveler içindir. Yalnız aynı kökenli çerçevelere bakılabilir.
//   - "button:text('Yükle')": son parçadaki öğelerden görünen yazısı (boşluk
//     sadeleştirilmiş) tam olarak bu olan en içteki öğe. input için value.
//
// Eski yardımcılar (şema 1) bu seçicileri bilmez; sunucu şema 2 haritayı
// onlara vermez (mapupdate.go, ?schema=).

import (
	"context"
	"fmt"
	"strings"

	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// MapSchema bu yardımcının anladığı en yüksek harita şeması. 3 (beta.12):
// Luca'ya yazmadan önce ana sayfa başlığından firma VKN/TCKN'si ve dönem
// doğrulanır (header.go); sunucu canlı (placeholder=false) Luca haritasını
// yalnız şema 3 yardımcıya verir. 4: cari listesi hesap sınıfı seçilerek
// okunur (accounts.class_select / classes / tckn); bunu bilmeyen yardımcı
// listeyi yarım okuyup var olan cariyi yeniden açardı.
const MapSchema = 4

// Seçici ekleri.
const (
	selAlt   = " || "
	selFrame = " >> "
	selText  = ":text("
)

// plainSelector seçici düz CSS mi (ek yok).
func plainSelector(sel string) bool {
	return !strings.Contains(sel, selAlt) && !strings.Contains(sel, selFrame) && !strings.Contains(sel, selText)
}

// hqSource çözücü: (sel, all) → öğe ya da null; all ise dizi.
const hqSource = `(function(sel,all){` +
	`function norm(s){return (s||"").replace(/\s+/g," ").trim()}` +
	`function txt(e){return norm(e.tagName==="INPUT"?(e.value||""):(e.innerText||e.textContent||""))}` +
	`function one(alt){var parts=alt.split(" >> ");var docs=[document];` +
	`for(var i=0;i<parts.length-1;i++){var next=[];for(var d=0;d<docs.length;d++){var fs=docs[d].querySelectorAll(parts[i].trim());` +
	`for(var k=0;k<fs.length;k++){var c=null;try{c=fs[k].contentDocument}catch(x){}if(c)next.push(c)}}docs=next}` +
	`var last=parts[parts.length-1].trim(),want=null;var m=last.match(/^(.*?):text\((["'])(.*)\2\)$/);` +
	`if(m){last=m[1].trim()||"*";want=norm(m[3])}var out=[];` +
	`for(var d2=0;d2<docs.length;d2++){var es=docs[d2].querySelectorAll(last);for(var k2=0;k2<es.length;k2++){var e=es[k2];` +
	`if(want!==null){if(txt(e)!==want)continue;var ch=e.querySelectorAll(last),deeper=false;` +
	`for(var j=0;j<ch.length;j++){if(txt(ch[j])===want){deeper=true;break}}if(deeper)continue}` +
	`out.push(e);if(!all)return out}}return out}` +
	`var alts=sel.split(" || ");for(var a=0;a<alts.length;a++){var r=[];try{r=one(alts[a])}catch(x){r=[]}` +
	`if(r.length)return all?r:r[0]}return all?[]:null})`

// jsEl seçicinin ilk öğesini veren JS ifadesi (yoksa null).
func jsEl(sel string) string {
	if plainSelector(sel) {
		return `document.querySelector(` + js(sel) + `)`
	}
	return hqSource + `(` + js(sel) + `,false)`
}

// jsAll seçicinin tüm öğelerini veren JS ifadesi (dizi).
func jsAll(sel string) string {
	if plainSelector(sel) {
		return `Array.from(document.querySelectorAll(` + js(sel) + `))`
	}
	return hqSource + `(` + js(sel) + `,true)`
}

// setFiles dosya alanına dosya verir. Düz seçici chromedp ile, genişletilmiş
// seçici (çerçeve içi) öğenin nesne kimliğiyle verilir.
func setFiles(ctx context.Context, sel string, files []string) error {
	if plainSelector(sel) {
		return chromedp.Do(ctx, chromedp.SetUploadFiles(chromedp.CSS(sel), files))
	}
	obj, err := chromedp.Run(ctx, chromedp.Evaluate[*runtime.RemoteObject](jsEl(sel)))
	if err != nil {
		return err
	}
	if obj == nil || obj.ObjectID == "" {
		return fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
	}
	defer func() {
		_, _ = chromedp.Call(context.WithoutCancel(ctx), runtime.ReleaseObject, runtime.ReleaseObjectParams{ObjectID: obj.ObjectID})
	}()
	_, err = chromedp.Call(ctx, dom.SetFileInputFiles, dom.SetFileInputFilesParams{Files: files, ObjectID: obj.ObjectID})
	return err
}

// clickAllShown seçicinin görünen tüm öğelerine basar (en çok max); basılan
// sayıyı döner. Açılır pencere kapatma için.
func clickAllShown(ctx context.Context, sel string, max int) (int, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[int](`(function(){var es=`+jsAll(sel)+`,n=0;`+
		`for(var i=0;i<es.length&&n<`+fmt.Sprint(max)+`;i++){var e=es[i];`+
		`if(e.offsetParent===null&&(e.ownerDocument.defaultView||window).getComputedStyle(e).position!=="fixed")continue;e.click();n++}return n})()`))
}

// chooseOption seçim kutusunda yazısı match işlevini (JS, yazıyı alır)
// sağlayan ilk seçeneği seçer ve change olayını yollar. Sonuç: ok, same
// (zaten seçili), none (seçenek yok), missing (kutu yok).
func chooseOption(ctx context.Context, sel, match string) (string, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[string](`(function(){var e=`+jsEl(sel)+
		`;if(!e||e.tagName!=="SELECT")return "missing";var f=`+match+
		`;var o=Array.from(e.options).find(function(o){return f((o.text||"").trim())});if(!o)return "none";`+
		`if(e.value===o.value)return "same";e.value=o.value;e.dispatchEvent(new Event("input",{bubbles:true}));`+
		`e.dispatchEvent(new Event("change",{bubbles:true}));return "ok"})()`))
}

// readOptions seçim kutusundaki seçeneklerin yazıları (en çok 4000).
// Kutu yoksa found=false.
func readOptions(ctx context.Context, sel string) ([]string, bool, error) {
	res, err := chromedp.Run(ctx, chromedp.Evaluate[*[]string](`(function(){var e=`+jsEl(sel)+
		`;if(!e||e.tagName!=="SELECT")return null;return Array.from(e.options).slice(0,4000).map(function(o){return (o.text||"").trim()})})()`))
	if err != nil {
		return nil, false, err
	}
	if res == nil {
		return nil, false, nil
	}
	return *res, true, nil
}

// selectOptionAt seçim kutusunda sırası verilen seçeneği seçer ve change
// olayını yollar. Sonuç: ok, same (zaten seçili), none (sıra yok), missing
// (kutu yok).
func selectOptionAt(ctx context.Context, sel string, idx int) (string, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[string](`(function(){var e=`+jsEl(sel)+
		`;if(!e||e.tagName!=="SELECT")return "missing";var o=e.options[`+fmt.Sprint(idx)+`];if(!o)return "none";`+
		`if(e.selectedIndex===`+fmt.Sprint(idx)+`)return "same";e.selectedIndex=`+fmt.Sprint(idx)+`;`+
		`e.dispatchEvent(new Event("input",{bubbles:true}));e.dispatchEvent(new Event("change",{bubbles:true}));return "ok"})()`))
}
