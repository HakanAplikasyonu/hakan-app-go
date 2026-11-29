package qnb

import "encoding/xml"

// Wire types of QNB eFinans connectorService (e-Fatura) and
// EarsivWebService (e-Arşiv).
//
// DOĞRULANMADI (unverified). The WSDL and the user guide are not public
// (research note B, 2026-11-28): only the service names, the test
// addresses and the wrapper method names of a community library are known
// (gelenBelgeleriListele, gidenBelgeleriListele; e-Arşiv faturaSorgula).
// Everything below that is not one of those names is an educated guess:
//
//   - the target namespaces,
//   - the request parameter names and the yyyyMMdd date format,
//   - the result element names (return, ettn, belgeNo, …),
//   - the download operations gelenBelgeleriIndir / gidenBelgeleriIndir
//     and their base64 (possibly zipped) UBL answer,
//   - the e-Arşiv faturaSorgula input / output shape.
//
// The shapes are kept in this one file so that the WSDL from QNB eFinans'
// test system can replace them without touching the client. Until then the
// client refuses to read an answer that does not have the expected root
// element (CodeUnexpectedResponse) instead of returning an empty list.

// Target namespaces (tahmin).
const (
	nsConnector = "http://service.connector.uut.cs.com.tr/"
	nsEArchive  = "http://service.earsiv.uut.cs.com.tr/"
)

// Operation names. The listing names are the community library's wrapper
// methods (olası: same as the SOAP operations); the download names are
// tahmin.
const (
	opInboxList      = "gelenBelgeleriListele"
	opOutboxList     = "gidenBelgeleriListele"
	opInboxDownload  = "gelenBelgeleriIndir"
	opOutboxDownload = "gidenBelgeleriIndir"
	opEArchiveQuery  = "faturaSorgula"
)

// docTypeInvoice is belgeTuru for e-Fatura (tahmin).
const docTypeInvoice = "FATURA"

// wireDate is the date format of the listing bounds (tahmin).
const wireDate = "20060102"

// listParams is the parametreler element of the listing calls (tahmin).
// Inbound listings filter by arrival date, outbound ones by send date.
type listParams struct {
	VKN     string `xml:"vergiTcKimlikNo"`
	DocType string `xml:"belgeTuru"`
	InFrom  string `xml:"baslangicGelisTarihi,omitempty"`
	InTo    string `xml:"bitisGelisTarihi,omitempty"`
	OutFrom string `xml:"baslangicGonderimTarihi,omitempty"`
	OutTo   string `xml:"bitisGonderimTarihi,omitempty"`
}

type listRequest struct {
	XMLName xml.Name
	NS      string     `xml:"xmlns:ser,attr"`
	Params  listParams `xml:"parametreler"`
}

// document is one return element of a listing (tahmin).
type document struct {
	ETTN         string `xml:"ettn"`
	Number       string `xml:"belgeNo"`
	IssueDate    string `xml:"belgeTarihi"`
	SenderVKN    string `xml:"gonderenVknTckn"`
	SenderName   string `xml:"gonderenUnvan"`
	ReceiverVKN  string `xml:"aliciVknTckn"`
	ReceiverName string `xml:"aliciUnvan"`
	Profile      string `xml:"senaryo"`
	Type         string `xml:"faturaTipi"`
	Payable      string `xml:"odenecekTutar"`
	Currency     string `xml:"paraBirimi"`
	Status       string `xml:"durum"`
	Received     string `xml:"gelisTarihi"`
	Sent         string `xml:"gonderimTarihi"`
}

// listResponse is <op>Response; XMLName is checked against the operation.
type listResponse struct {
	XMLName xml.Name
	Docs    []document `xml:"return"`
}

// downloadParams is the parametreler element of a download (tahmin).
type downloadParams struct {
	VKN     string `xml:"vergiTcKimlikNo"`
	ETTN    string `xml:"ettnler"`
	DocType string `xml:"belgeTuru"`
	Format  string `xml:"belgeFormati"`
}

type downloadRequest struct {
	XMLName xml.Name
	NS      string         `xml:"xmlns:ser,attr"`
	Params  downloadParams `xml:"parametreler"`
}

// downloadResponse carries the base64 content (tahmin: ZIP of the UBL).
type downloadResponse struct {
	XMLName xml.Name
	Content []string `xml:"return"`
}

// earchiveQuery is faturaSorgula (tahmin): input is a JSON text.
type earchiveQuery struct {
	XMLName xml.Name `xml:"ser:faturaSorgula"`
	NS      string   `xml:"xmlns:ser,attr"`
	Input   string   `xml:"input"`
}

// earchiveInput is the JSON of faturaSorgula's input (tahmin).
type earchiveInput struct {
	VKN    string `json:"vkn"`
	UUID   string `json:"faturaUuid"`
	Format string `json:"donenBelgeFormati"`
}

type earchiveResponse struct {
	XMLName xml.Name
	Return  struct {
		ResultCode string `xml:"resultCode"`
		ResultText string `xml:"resultText"`
		Output     string `xml:"output"`
	} `xml:"return"`
}

// earchiveOK is the success result code (tahmin).
const earchiveOK = "AE00000"
