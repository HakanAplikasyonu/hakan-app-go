// Package qnb is a read-only client for QNB eFinans (QNB eSolutions): the
// e-Fatura connectorService and the e-Arşiv EarsivWebService (SOAP). It
// registers itself as "qnb" in go-ubltr's provider registry, so the
// entegrator module opens it like the other integrators.
//
// DOĞRULANMADI: the adapter has not been run against a QNB eFinans test
// user. Operation names and SOAP bodies follow the research note (B) and
// are partly guesses (wire.go lists which). The client therefore never
// turns an answer it cannot read into an empty listing: an unknown root
// element, a missing ETTN or a "no such operation" fault is an error with
// CodeUnexpectedResponse, which the connection test shows in plain
// Turkish. Before going live QNB eFinans must provide a test user, the
// WSDL and the user guide.
//
// Flow: every call carries a WS-Security UsernameToken (web-service user
// name and password; tahmin) and the taxpayer's VKN in the body. Listings
// go one day per call (Page.Next is the next day); UBL downloads go by
// ETTN. Only listing and download are implemented: sending, answering and
// cancelling are not (read rule, 30 §5).
package qnb

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/furkanmeclis/go-ubltr/provider"
	"github.com/furkanmeclis/go-ubltr/provider/pack"
	"github.com/furkanmeclis/go-ubltr/provider/soap"
)

// Name is the registry name.
const Name = "qnb"

// Test system addresses (research note B: kesin, community README). The
// live addresses are given by QNB eFinans per contract and are not
// hard-coded: they come from the connection form (Options "endpoint",
// "earchive_endpoint").
const (
	TestEndpoint         = "https://erpefaturatest.cs.com.tr:8443/efatura/ws/connectorService"
	EArchiveTestEndpoint = "https://earsivtest.efinans.com.tr/earsiv/ws/EarsivWebService"
)

// Error codes of this client (provider.Error.Code).
const (
	// CodeUnexpectedResponse: QNB answered, but not in the shape this
	// unverified adapter expects (wrong root element, missing ETTN, unknown
	// operation). Never reported as an empty list.
	CodeUnexpectedResponse = "UNEXPECTED_RESPONSE"
	// CodeEndpointMissing: a live connection without the service address
	// QNB eFinans gave the taxpayer.
	CodeEndpointMissing = "ENDPOINT_MISSING"
)

// Config configures a Provider.
type Config struct {
	Username, Password string
	// VKN is the taxpayer's own VKN/TCKN, sent with every call.
	VKN string
	// Endpoint is the connectorService URL; EArchiveEndpoint the
	// EarsivWebService URL. Empty: the test address when Test is set.
	Endpoint, EArchiveEndpoint string
	Test                       bool
	HTTP                       provider.Doer
}

// Provider is the QNB eFinans client.
type Provider struct {
	cfg    Config
	ws     *soap.Client
	earsiv *soap.Client
}

var (
	_ provider.Provider     = (*Provider)(nil)
	_ provider.InboxLister  = (*Provider)(nil)
	_ provider.OutboxLister = (*Provider)(nil)
	_ provider.Fetcher      = (*Provider)(nil)
)

func perr(kind provider.ErrorKind, op, code, msg string) *provider.Error {
	return &provider.Error{Kind: kind, Provider: Name, Op: op, Code: code, Message: msg}
}

// New returns a Provider. A live connection without an address is an
// error (CodeEndpointMissing): the address is never guessed.
func New(cfg Config) (*Provider, error) {
	cfg.Username, cfg.VKN = strings.TrimSpace(cfg.Username), strings.TrimSpace(cfg.VKN)
	if cfg.Username == "" || cfg.Password == "" {
		return nil, perr(provider.KindAuth, "open", "", "web servis kullanıcı adı ve şifresi gerekli")
	}
	if cfg.VKN == "" {
		return nil, perr(provider.KindInvalidRequest, "open", "", "mükellefin VKN/TCKN'si gerekli")
	}
	ep := strings.TrimSpace(cfg.Endpoint)
	if ep == "" && cfg.Test {
		ep = TestEndpoint
	}
	if ep == "" {
		return nil, perr(provider.KindInvalidRequest, "open", CodeEndpointMissing, "QNB eFinans canlı servis adresi girilmedi")
	}
	ea := strings.TrimSpace(cfg.EArchiveEndpoint)
	if ea == "" && cfg.Test {
		ea = EArchiveTestEndpoint
	}
	doer := cfg.HTTP
	if doer == nil {
		doer = &http.Client{Timeout: 2 * time.Minute}
	}
	hdr := soap.NewUsernameToken(cfg.Username, cfg.Password)
	p := &Provider{cfg: cfg, ws: &soap.Client{URL: ep, HTTP: doer, Header: hdr, Provider: Name}}
	if ea != "" {
		p.earsiv = &soap.Client{URL: ea, HTTP: doer, Header: hdr, Provider: Name}
	}
	return p, nil
}

// Open is the registry factory. Endpoint (an override: tests, the
// connection test's fakes) wins over Options["endpoint"]; with an override
// and no e-Arşiv address the override serves both services.
func Open(c provider.Config) (provider.Provider, error) {
	cfg := Config{
		Username: c.Username, Password: c.Password, VKN: c.VKN, Test: c.Test, HTTP: c.HTTP,
		Endpoint: c.Endpoint, EArchiveEndpoint: c.Options["earchive_endpoint"],
	}
	// The Options addresses come from the connection form (user input):
	// only QNB eFinans https hosts are called. c.Endpoint is the operator's
	// override (configuration, tests), not user input.
	if err := checkEndpoint("open", c.Options["earchive_endpoint"]); err != nil {
		return nil, err
	}
	if cfg.Endpoint == "" {
		if err := checkEndpoint("open", c.Options["endpoint"]); err != nil {
			return nil, err
		}
		cfg.Endpoint = c.Options["endpoint"]
	} else if cfg.EArchiveEndpoint == "" {
		cfg.EArchiveEndpoint = c.Endpoint
	}
	return New(cfg)
}

func init() { provider.Register(Name, Open) }

// Name implements provider.Provider.
func (p *Provider) Name() string { return Name }

// Capabilities implements provider.Provider. e-Arşiv can be downloaded
// (faturaSorgula) but not listed.
func (p *Provider) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Operations: map[provider.DocumentKind][]provider.Operation{
			provider.EInvoice: {provider.OpListInbox, provider.OpListOutbox, provider.OpFetch},
			provider.EArchive: {provider.OpFetch},
		},
		Formats:         []provider.Format{provider.FormatUBL},
		Protocol:        "soap",
		MinPollInterval: 15 * time.Minute,
		TestEndpoint:    true,
	}
}

// istanbul is the zone of the date-only bounds.
var istanbul = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Istanbul"); err == nil {
		return l
	}
	return time.FixedZone("TRT", 3*60*60)
}()

// ListInbox implements provider.InboxLister (gelenBelgeleriListele).
func (p *Provider) ListInbox(ctx context.Context, q provider.ListQuery) (*provider.Page, error) {
	return p.list(ctx, q, provider.Inbound)
}

// ListOutbox implements provider.OutboxLister (gidenBelgeleriListele).
func (p *Provider) ListOutbox(ctx context.Context, q provider.ListQuery) (*provider.Page, error) {
	return p.list(ctx, q, provider.Outbound)
}

func day(t time.Time) time.Time {
	l := t.In(istanbul)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, istanbul)
}

// list asks for one day of the window: the day of q.From, or the day in
// q.Cursor. The bounds are dates (tahmin), so the answer is cut to
// [From, To] by the document's arrival / send time when it has one.
// q.Limit is not sent: the service has no known page size.
func (p *Provider) list(ctx context.Context, q provider.ListQuery, dir provider.Direction) (*provider.Page, error) {
	op, opName := provider.OpListInbox, opInboxList
	if dir == provider.Outbound {
		op, opName = provider.OpListOutbox, opOutboxList
	}
	if q.Kind != "" && q.Kind != provider.EInvoice {
		return nil, provider.Unsupported(Name, op, q.Kind)
	}
	to := q.To
	if to.IsZero() {
		to = time.Now()
	}
	from := q.From
	if from.IsZero() {
		from = to
	}
	d := day(from)
	if q.Cursor != "" {
		c, err := time.ParseInLocation(time.DateOnly, q.Cursor, istanbul)
		if err != nil {
			return nil, perr(provider.KindInvalidRequest, string(op), "", "geçersiz sayfa imleci")
		}
		d = c
	}
	date := d.Format(wireDate)
	params := listParams{VKN: p.cfg.VKN, DocType: docTypeInvoice}
	if dir == provider.Inbound {
		params.InFrom, params.InTo = date, date
	} else {
		params.OutFrom, params.OutTo = date, date
	}
	var resp listResponse
	err := p.call(ctx, p.ws, string(op), opName, listRequest{
		XMLName: xml.Name{Local: "ser:" + opName}, NS: nsConnector, Params: params,
	}, &resp)
	if err != nil {
		var f *soap.Fault
		if provider.KindOf(err) == provider.KindNotFound && errors.As(err, &f) {
			// An explicit "no document" fault is an answer, not a parse
			// failure; an HTTP 404 (wrong address) stays an error.
			return p.next(&provider.Page{}, d, to), nil
		}
		return nil, err
	}
	page := &provider.Page{Items: make([]provider.DocumentInfo, 0, len(resp.Docs))}
	for _, doc := range resp.Docs {
		info := documentInfo(doc, dir)
		if info.UUID == "" {
			return nil, perr(provider.KindUnknown, string(op), CodeUnexpectedResponse, "QNB eFinans yanıtındaki belgede ETTN okunamadı")
		}
		if !info.CreatedAt.IsZero() && (info.CreatedAt.Before(q.From) || info.CreatedAt.After(to)) {
			continue
		}
		page.Items = append(page.Items, info)
	}
	return p.next(page, d, to), nil
}

func (p *Provider) next(page *provider.Page, d, to time.Time) *provider.Page {
	n := d.AddDate(0, 0, 1)
	if !n.After(to) {
		page.Next = n.Format(time.DateOnly)
	}
	return page
}

func documentInfo(d document, dir provider.Direction) provider.DocumentInfo {
	created := d.Received
	if dir == provider.Outbound {
		created = d.Sent
	}
	return provider.DocumentInfo{
		Kind:         provider.EInvoice,
		Direction:    dir,
		UUID:         strings.ToLower(strings.TrimSpace(d.ETTN)),
		ID:           strings.TrimSpace(d.Number),
		Profile:      strings.TrimSpace(d.Profile),
		Type:         strings.TrimSpace(d.Type),
		IssueDate:    isoDate(d.IssueDate),
		SenderVKN:    strings.TrimSpace(d.SenderVKN),
		SenderName:   strings.TrimSpace(d.SenderName),
		ReceiverVKN:  strings.TrimSpace(d.ReceiverVKN),
		ReceiverName: strings.TrimSpace(d.ReceiverName),
		Currency:     strings.TrimSpace(d.Currency),
		Payable:      strings.TrimSpace(d.Payable),
		// The status vocabulary is unknown: the raw value is kept and the
		// entegrator status table marks it STATUS_UNVERIFIED.
		Status:       provider.StatusUnknown,
		ProviderCode: strings.TrimSpace(d.Status),
		CreatedAt:    parseTime(created),
	}
}

var timeLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05", "20060102150405", time.DateOnly, wireDate}

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range timeLayouts {
		if t, err := time.ParseInLocation(layout, s, istanbul); err == nil {
			return t
		}
	}
	return time.Time{}
}

// isoDate returns belgeTarihi as yyyy-MM-dd when it parses.
func isoDate(s string) string {
	if t := parseTime(s); !t.IsZero() {
		return t.In(istanbul).Format(time.DateOnly)
	}
	return strings.TrimSpace(s)
}

// Fetch implements provider.Fetcher: e-Fatura by gelen/gidenBelgeleriIndir,
// e-Arşiv by faturaSorgula; UBL only.
func (p *Provider) Fetch(ctx context.Context, q provider.FetchQuery) (*provider.FetchResult, error) {
	id := strings.TrimSpace(q.UUID)
	if id == "" {
		return nil, perr(provider.KindInvalidRequest, "fetch", "", "ETTN gerekli")
	}
	if q.Format != "" && q.Format != provider.FormatUBL {
		return nil, perr(provider.KindInvalidRequest, "fetch", "", "yalnızca UBL indirilebilir")
	}
	var (
		raw string
		err error
	)
	switch q.Kind {
	case "", provider.EInvoice:
		raw, err = p.fetchInvoice(ctx, id, q.Direction)
	case provider.EArchive:
		raw, err = p.fetchEArchive(ctx, id)
	default:
		return nil, provider.Unsupported(Name, provider.OpFetch, q.Kind)
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return nil, perr(provider.KindNotFound, "fetch", "", "belge "+id+" bulunamadı")
	}
	data, err := decodeContent(raw)
	if err != nil {
		return nil, &provider.Error{Kind: provider.KindUnknown, Provider: Name, Op: "fetch", Code: CodeUnexpectedResponse, Message: "QNB eFinans belge içeriği çözülemedi", Err: err}
	}
	return &provider.FetchResult{Format: provider.FormatUBL, ContentType: "application/xml", Data: data}, nil
}

func (p *Provider) fetchInvoice(ctx context.Context, id string, dir provider.Direction) (string, error) {
	opName := opInboxDownload
	if dir == provider.Outbound {
		opName = opOutboxDownload
	}
	var resp downloadResponse
	err := p.call(ctx, p.ws, "fetch", opName, downloadRequest{
		XMLName: xml.Name{Local: "ser:" + opName}, NS: nsConnector,
		Params: downloadParams{VKN: p.cfg.VKN, ETTN: id, DocType: docTypeInvoice, Format: "UBL"},
	}, &resp)
	if err != nil || len(resp.Content) == 0 {
		return "", err
	}
	return resp.Content[0], nil
}

func (p *Provider) fetchEArchive(ctx context.Context, id string) (string, error) {
	if p.earsiv == nil {
		return "", perr(provider.KindInvalidRequest, "fetch", CodeEndpointMissing, "QNB eFinans e-Arşiv servis adresi girilmedi")
	}
	in, _ := json.Marshal(earchiveInput{VKN: p.cfg.VKN, UUID: id, Format: "UBL"})
	var resp earchiveResponse
	if err := p.call(ctx, p.earsiv, "fetch", opEArchiveQuery, earchiveQuery{NS: nsEArchive, Input: string(in)}, &resp); err != nil {
		return "", err
	}
	r := resp.Return
	if c := strings.TrimSpace(r.ResultCode); c != earchiveOK {
		if c == "" {
			return "", perr(provider.KindUnknown, "fetch", CodeUnexpectedResponse, "QNB eFinans e-Arşiv yanıtında sonuç kodu yok")
		}
		return "", perr(faultKind(r.ResultText), "fetch", c, strings.TrimSpace(r.ResultText))
	}
	return r.Output, nil
}

func decodeContent(s string) ([]byte, error) {
	b, err := pack.FromBase64(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	for i := 0; i < 2 && pack.IsZip(b); i++ {
		if _, b, err = pack.UnzipOne(b); err != nil {
			return nil, err
		}
	}
	if len(b) == 0 {
		return nil, errors.New("empty content")
	}
	return b, nil
}

// call runs one SOAP call and checks that the answer's root element is
// <opName>Response: anything else is CodeUnexpectedResponse, never an
// empty result. SOAPAction is sent empty (tahmin: JAX-WS services dispatch
// by the body element; a SOAPAction the WSDL does not declare can be
// refused).
func (p *Provider) call(ctx context.Context, ws *soap.Client, op, opName string, req, resp any) error {
	raw, err := ws.Do(ctx, "", req)
	if err != nil {
		return classify(op, err)
	}
	var root struct{ XMLName xml.Name }
	if err := soap.DecodeBody(raw, &root); err != nil || root.XMLName.Local != opName+"Response" {
		got := root.XMLName.Local
		if got == "" {
			got = "boş"
		}
		return &provider.Error{Kind: provider.KindUnknown, Provider: Name, Op: op, Code: CodeUnexpectedResponse,
			Message: "QNB eFinans yanıtı beklenen biçimde değil (" + opName + "Response yerine " + got + ")", Err: err}
	}
	if err := soap.DecodeBody(raw, resp); err != nil {
		return &provider.Error{Kind: provider.KindUnknown, Provider: Name, Op: op, Code: CodeUnexpectedResponse,
			Message: "QNB eFinans yanıtı okunamadı", Err: err}
	}
	return nil
}

// classify turns a soap/transport error into a *provider.Error the office
// can act on. SOAP faults are read by their text: QNB publishes no error
// code table (none public).
func classify(op string, err error) *provider.Error {
	var pe *provider.Error
	if !errors.As(err, &pe) {
		pe = provider.TransportError(Name, op, err)
	}
	out := *pe
	out.Provider, out.Op = Name, op
	var ne net.Error
	if out.Kind == provider.KindTransport && errors.As(err, &ne) && ne.Timeout() {
		out.Kind = provider.KindTimeout
	}
	var f *soap.Fault
	if !errors.As(err, &f) {
		return &out
	}
	out.Message = strings.TrimSpace(f.Reason)
	out.Kind = faultKind(out.Message)
	if out.Kind == provider.KindUnknown && unknownOperation(out.Message) {
		out.Code = CodeUnexpectedResponse
	}
	out.Retryable = out.Kind == provider.KindUnavailable || out.Kind == provider.KindTimeout
	return &out
}

func lower(s string) string { return strings.ToLowerSpecial(unicode.TurkishCase, s) }

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// unknownOperation: the service does not know the operation or the body
// (JAX-WS / CXF texts): the guessed wire shape is wrong.
func unknownOperation(msg string) bool {
	return containsAny(lower(msg), "dispatch method", "no such operation", "unexpected wrapper", "unexpected element",
		"unmarshalling error", "unknown operation", "operation not found")
}

// faultKind reads a fault text.
func faultKind(msg string) provider.ErrorKind {
	m := lower(msg)
	credential := containsAny(m, "şifre", "sifre", "parola", "password", "kullanıcı adı", "kullanici adi", "username",
		"authentication", "kimlik doğrulama", "giriş başarısız")
	switch {
	case unknownOperation(m):
		return provider.KindUnknown
	case !credential && containsAny(m, "yetki", "izin", "permission", "not authorized", "unauthorized"):
		return provider.KindPermission
	case credential:
		return provider.KindAuth
	case containsAny(m, "bulunamad", "not found", "kayıt yok", "kayit yok"):
		return provider.KindNotFound
	case containsAny(m, "zaman aşımı", "timeout"):
		return provider.KindTimeout
	case containsAny(m, "service unavailable", "bakım", "hizmet dışı"):
		return provider.KindUnavailable
	}
	return provider.KindUnknown
}
