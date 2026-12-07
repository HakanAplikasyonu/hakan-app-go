package helper

import (
	"fmt"
	"html"
	"net/http"
	"strings"
	"testing"
	"time"
)

// partyList Luca'nın "Cari Hesap Planı Listesi" ekranının sahtesi: liste bir
// seferde tek hesap sınıfını gösterir, sınıf seçilince form yeniden yüklenir.
// VKN ve TCKN ayrı hücrelerdedir; kod ve ad hücrelerinin sınıfı yoktur.
func (fl *fakeLuca) partyList(w http.ResponseWriter, r *http.Request) {
	if !loggedIn(r) {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	class := r.URL.Query().Get("HKTEKSECILI")
	if class == "" {
		class = "1"
	} else {
		// Gerçek ekran gibi: yeni liste gecikerek gelir.
		time.Sleep(700 * time.Millisecond)
	}
	fl.mu.Lock()
	defer fl.mu.Unlock()
	var b strings.Builder
	b.WriteString(`<form name="hesapPlaniBaBsForm" method="get" action="/cari-plani"><select id="HKTEKSECILI" name="HKTEKSECILI" onchange="this.form.submit()">`)
	for _, c := range []string{"1", "2", "3"} {
		sel := ""
		if c == class {
			sel = " selected"
		}
		fmt.Fprintf(&b, `<option value="%s"%s>%s SINIF</option>`, c, sel, c)
	}
	b.WriteString(`</select></form><table class="data-table">`)
	fmt.Fprintf(&b, `<tr hesapid="%s0" tip="K"><td>%s20</td><td>ANA HESAP</td><td class="vergi-no"></td><td class="tck-no"></td></tr>`, class, class)
	for i, a := range fl.accounts {
		if !strings.HasPrefix(a.Code, class) {
			continue
		}
		vkn, tckn := a.VKN, ""
		if len(a.VKN) == 11 {
			vkn, tckn = "", a.VKN
		}
		fmt.Fprintf(&b, `<tr hesapid="%d" tip="B"><td>%s</td><td>%s</td><td class="vergi-no">%s</td><td class="tck-no">%s</td></tr>`,
			i+1, a.Code, html.EscapeString(a.Name), vkn, tckn)
	}
	b.WriteString(`</table>`)
	htmlPage(w, b.String())
}

// Cari listesi sınıf sınıf okunur; şahıs carisinin kimlik numarası TCKN
// hücresinden gelir ve bir sınıfın satırları ötekine karışmaz.
func TestReadAccountsByClass(t *testing.T) {
	fl := newFakeLuca(t)
	fl.accounts = append(fl.accounts, Account{Code: "320.01.E11", Name: "Şahıs Tedarikçi", VKN: "12345678901"})
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	autoUser(ctx, t, h, events, nil)
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	if err := h.EnsureSession(ctx); err != nil {
		t.Fatal(err)
	}
	h.Map.Accounts = AccountsMap{
		URL: "/cari-plani", Ready: "#HKTEKSECILI",
		Row: "table.data-table tr[hesapid]", Code: "td:nth-child(1)", Name: "td:nth-child(2)",
		VKN: "td.vergi-no", TCKN: "td.tck-no",
		ClassSelect: "#HKTEKSECILI", Classes: []string{"1", "3"},
	}
	accs, err := h.ReadAccounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, a := range accs {
		got[a.Code] = a.VKN
	}
	want := map[string]string{
		"120": "", "120.01.001": "7777777777",
		"320": "", "320.01.E09": "5555555555", "320.01.E10": "1111111111", "320.01.E11": "12345678901",
	}
	if len(accs) != len(want) {
		t.Fatalf("hesaplar = %+v", accs)
	}
	for code, vkn := range want {
		if v, ok := got[code]; !ok || v != vkn {
			t.Fatalf("%s: vkn = %q (var mı: %v); hepsi = %+v", code, v, ok, accs)
		}
	}

	// Listede olmayan sınıf istenirse tahmin edilmez, okuma durur.
	h.Map.Accounts.Classes = []string{"9"}
	if _, err := h.ReadAccounts(ctx); err == nil {
		t.Fatal("olmayan sınıf hata vermeli")
	}
}
