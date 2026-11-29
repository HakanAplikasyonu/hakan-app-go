package testfakes

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/furkanmeclis/go-ubltr/provider/pack"
)

// QNB eFinans web-service user the fake accepts (test values, not a real
// account).
const (
	QNBUsername = "qnb_ws"
	QNBPassword = "qnb-fake"
)

// QNBDoc is one document of the fake's inbox or outbox.
type QNBDoc struct {
	ETTN, Number string
	Incoming     bool
	// Created is the arrival (incoming) or send (outgoing) time.
	Created time.Time
	UBL     []byte
}

// QNB fakes QNB eFinans connectorService and EarsivWebService as the
// unverified qnb adapter calls them (wire shapes are guesses, see
// entegrator/qnb/wire.go): WS-Security UsernameToken, gelen/
// gidenBelgeleriListele by date (yyyyMMdd, one day), gelen/
// gidenBelgeleriIndir by ETTN (base64 ZIP), e-Arşiv faturaSorgula (JSON
// input). A wrong user answers a fault with the usual Turkish text.
type QNB struct {
	mu   sync.Mutex
	Docs []QNBDoc
	// EArchive holds e-Arşiv UBLs by ETTN.
	EArchive map[string][]byte
	// Odd answers every call with a root element the adapter does not
	// expect (the shape guess is wrong).
	Odd bool
	// Calls logs every call: "gelenBelgeleriListele 20261110" or
	// "gelenBelgeleriIndir <ettn>".
	Calls    []string
	LastBody string
}

type qnbRequest struct {
	Header struct {
		User     string `xml:"Security>UsernameToken>Username"`
		Password string `xml:"Security>UsernameToken>Password"`
	} `xml:"Header"`
	Body struct {
		Req struct {
			XMLName xml.Name
			Params  struct {
				VKN     string `xml:"vergiTcKimlikNo"`
				InFrom  string `xml:"baslangicGelisTarihi"`
				OutFrom string `xml:"baslangicGonderimTarihi"`
				ETTN    string `xml:"ettnler"`
			} `xml:"parametreler"`
			Input string `xml:"input"`
		} `xml:",any"`
	} `xml:"Body"`
}

func qnbWrite(w http.ResponseWriter, status int, inner string) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	if status != 0 {
		w.WriteHeader(status)
	}
	_, _ = w.Write([]byte(`<S:Envelope xmlns:S="http://schemas.xmlsoap.org/soap/envelope/"><S:Body>` + inner + `</S:Body></S:Envelope>`))
}

func qnbFault(w http.ResponseWriter, msg string) {
	qnbWrite(w, http.StatusInternalServerError, `<S:Fault><faultcode>S:Server</faultcode><faultstring>`+html.EscapeString(msg)+`</faultstring></S:Fault>`)
}

func (f *QNB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var b bytes.Buffer
	_, _ = b.ReadFrom(r.Body)
	f.LastBody = b.String()
	var req qnbRequest
	if err := xml.Unmarshal(b.Bytes(), &req); err != nil {
		qnbFault(w, "Unmarshalling Error: "+err.Error())
		return
	}
	if req.Header.User != QNBUsername || req.Header.Password != QNBPassword {
		qnbFault(w, "Kullanıcı adı veya şifre hatalı")
		return
	}
	op := req.Body.Req.XMLName.Local
	if f.Odd {
		qnbWrite(w, 0, `<ns2:baskaBirYanit xmlns:ns2="http://service.connector.uut.cs.com.tr/"/>`)
		return
	}
	ns := `xmlns:ns2="http://service.connector.uut.cs.com.tr/"`
	switch op {
	case "gelenBelgeleriListele", "gidenBelgeleriListele":
		incoming := op == "gelenBelgeleriListele"
		date := req.Body.Req.Params.InFrom
		if !incoming {
			date = req.Body.Req.Params.OutFrom
		}
		f.Calls = append(f.Calls, op+" "+date)
		var sb strings.Builder
		fmt.Fprintf(&sb, `<ns2:%sResponse %s>`, op, ns)
		for _, d := range f.Docs {
			if d.Incoming != incoming || d.Created.In(edmZone).Format("20060102") != date {
				continue
			}
			at := d.Created.In(edmZone).Format("2006-01-02T15:04:05")
			fmt.Fprintf(&sb, `<return><ettn>%s</ettn><belgeNo>%s</belgeNo><belgeTarihi>%s</belgeTarihi>`, strings.ToUpper(d.ETTN), d.Number, d.Created.In(edmZone).Format("20060102"))
			fmt.Fprintf(&sb, `<gonderenVknTckn>1234567801</gonderenVknTckn><gonderenUnvan>Tedarikçi A.Ş.</gonderenUnvan><aliciVknTckn>%s</aliciVknTckn>`, req.Body.Req.Params.VKN)
			sb.WriteString(`<senaryo>TEMELFATURA</senaryo><faturaTipi>SATIS</faturaTipi><odenecekTutar>1180.00</odenecekTutar><paraBirimi>TRY</paraBirimi><durum>KABUL</durum>`)
			if incoming {
				fmt.Fprintf(&sb, `<gelisTarihi>%s</gelisTarihi>`, at)
			} else {
				fmt.Fprintf(&sb, `<gonderimTarihi>%s</gonderimTarihi>`, at)
			}
			sb.WriteString(`</return>`)
		}
		fmt.Fprintf(&sb, `</ns2:%sResponse>`, op)
		qnbWrite(w, 0, sb.String())
	case "gelenBelgeleriIndir", "gidenBelgeleriIndir":
		id := req.Body.Req.Params.ETTN
		f.Calls = append(f.Calls, op+" "+id)
		var sb strings.Builder
		fmt.Fprintf(&sb, `<ns2:%sResponse %s>`, op, ns)
		for _, d := range f.Docs {
			if strings.EqualFold(d.ETTN, id) && d.Incoming == (op == "gelenBelgeleriIndir") {
				z, _ := pack.Zip(strings.ToLower(d.ETTN)+".xml", d.UBL)
				sb.WriteString(`<return>` + base64.StdEncoding.EncodeToString(z) + `</return>`)
			}
		}
		fmt.Fprintf(&sb, `</ns2:%sResponse>`, op)
		qnbWrite(w, 0, sb.String())
	case "faturaSorgula":
		var in struct {
			UUID string `json:"faturaUuid"`
		}
		_ = json.Unmarshal([]byte(req.Body.Req.Input), &in)
		f.Calls = append(f.Calls, op+" "+in.UUID)
		ubl, ok := f.EArchive[strings.ToLower(in.UUID)]
		ret := `<return><resultCode>AE00042</resultCode><resultText>Fatura bulunamadı</resultText></return>`
		if ok {
			ret = `<return><resultCode>AE00000</resultCode><resultText>Başarılı</resultText><output>` + base64.StdEncoding.EncodeToString(ubl) + `</output></return>`
		}
		qnbWrite(w, 0, `<ns2:faturaSorgulaResponse xmlns:ns2="http://service.earsiv.uut.cs.com.tr/">`+ret+`</ns2:faturaSorgulaResponse>`)
	default:
		qnbFault(w, "Cannot find dispatch method for {http://service.connector.uut.cs.com.tr/}"+op)
	}
}
