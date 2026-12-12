package statement

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
	aiusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
)

// FormatPhoto is a photographed paper statement (#780 madde 5).
const FormatPhoto = "photo"

// ErrPhotoUnreadable: the photo could not be read into a movement table
// (no AI reader, the office turned statement AI off, or the answer is not
// a table). The upload then goes to the office like any unreadable file.
var ErrPhotoUnreadable = errors.New("statement: photo statement could not be read")

// PhotoRequest is one statement photo to read.
type PhotoRequest struct {
	OrganizationID int64
	TaxpayerID     int64
	MediaType      string
	Data           []byte
}

// PhotoReader turns a statement photo into table rows: the header row
// first, then one row per movement, cells as printed.
type PhotoReader interface {
	ReadTable(ctx context.Context, in PhotoRequest) ([][]string, error)
}

// WithPhotoReader sets the photo statement reader (nil: photos are not
// read).
func (im *Importer) WithPhotoReader(r PhotoReader) *Importer {
	im.photo = r
	return im
}

// photoMedia is the image type of a statement photo; "" for other files.
func photoMedia(data []byte) string {
	switch m := http.DetectContentType(head(data, 512)); m {
	case "image/jpeg", "image/png", "image/webp":
		return m
	}
	return ""
}

// readPhoto reads a statement photo with the AI table reader. The rows
// then go through the same table parser and the same check as a PDF: the
// running balance must add up line by line (statementFromRows), so a
// misread amount stops the import instead of reaching the books.
func (im *Importer) readPhoto(ctx context.Context, req Request, media string, tpls []Template) ([]Statement, error) {
	if im.photo == nil {
		return nil, ErrPhotoUnreadable
	}
	ai, err := im.columnAI(ctx, req.OrganizationID)
	if err != nil {
		return nil, err
	}
	if im.ai != nil && ai == nil {
		// The office turned statement AI off (SettingStatementAI).
		return nil, ErrPhotoUnreadable
	}
	rows, err := im.photo.ReadTable(ctx, PhotoRequest{OrganizationID: req.OrganizationID, TaxpayerID: req.TaxpayerID, MediaType: media, Data: req.Data})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPhotoUnreadable, err)
	}
	st, err := statementFromRows(rows, FormatPhoto, tpls)
	if err != nil {
		return nil, err
	}
	return []Statement{st}, nil
}

// AIPhotoReader reads statement photos with the AI module. The photo goes
// through the module's image redaction (IBAN, VKN / TCKN and names are
// blacked out before it leaves the server) like a receipt photo.
type AIPhotoReader struct{ ai Completer }

// NewAIPhotoReader builds the reader.
func NewAIPhotoReader(ai Completer) *AIPhotoReader { return &AIPhotoReader{ai: ai} }

// PurposePhoto is the AI cost report purpose of a statement photo read.
const PurposePhoto = "bank_statement_photo"

const photoPrompt = `Bir Türk bankasının kâğıt hesap ekstresinin fotoğrafındaki hareket tablosunu aynen yazarsın. Yalnızca görselde yazanı aktar; hesap yapma, satır ekleme, düzeltme. Yalnızca şu JSON nesnesini döndür:
{"account":"<hesap IBAN'ı ya da hesap numarası>","rows":[["<başlık 1>","<başlık 2>",...],["<hücre>",...],...]}
account: ekstrenin üst kısmında yazan hesabın IBAN'ı (ya da hesap numarası); görünmüyorsa "" yaz. İlk satır tablonun başlık satırıdır (ör. "Tarih", "Açıklama", "Tutar", "Bakiye" ya da "Borç", "Alacak"); sonra her hareket bir satır, hücreler başlık sırasıyla ve ekstrede yazıldığı gibi (tarih "GG.AA.YYYY", tutarlar "1.250,40" ya da "-1.250,40"). Bakiye sütunu varsa mutlaka yaz. Devreden / önceki bakiye satırını ve kapanış / dönem sonu bakiyesi satırını da tablodaki yeriyle yaz. Okuyamadığın hücreyi boş bırak. Siyahla kapatılmış alanlar için verilen belirteçleri aynen yaz.`

// ReadTable implements PhotoReader.
func (r *AIPhotoReader) ReadTable(ctx context.Context, in PhotoRequest) ([][]string, error) {
	if r == nil || r.ai == nil || !r.ai.Enabled() {
		return nil, errors.New("ai is not configured")
	}
	var tp *int64
	if in.TaxpayerID > 0 {
		tp = &in.TaxpayerID
	}
	photo := provider.ImageBlock(in.MediaType, base64.StdEncoding.EncodeToString(in.Data))
	res, err := r.ai.Complete(ctx, aiusecase.Call{
		OrganizationID: in.OrganizationID, TaxpayerID: tp, Purpose: PurposePhoto,
		System:    []provider.SystemBlock{{Text: photoPrompt, Cache: true}},
		Messages:  []provider.Message{{Role: provider.RoleUser, Content: []provider.Block{photo, provider.TextBlock("Ekstredeki hareket tablosunu yaz.")}}},
		MaxTokens: 8000,
	})
	if err != nil {
		return nil, fmt.Errorf("ai call: %w", err)
	}
	return parsePhotoAnswer(res.Message.Text())
}

// maxPhotoRows bounds the rows of one photo (a page holds a few dozen).
const maxPhotoRows = 400

func parsePhotoAnswer(text string) ([][]string, error) {
	i, j := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}')
	if i < 0 || j <= i {
		return nil, errors.New("answer has no JSON object")
	}
	var ans struct {
		Account any     `json:"account"`
		Rows    [][]any `json:"rows"`
	}
	if err := json.Unmarshal([]byte(text[i:j+1]), &ans); err != nil {
		return nil, fmt.Errorf("invalid JSON: %v", err)
	}
	if len(ans.Rows) < 2 || len(ans.Rows) > maxPhotoRows {
		return nil, fmt.Errorf("%d rows", len(ans.Rows))
	}
	out := make([][]string, 0, len(ans.Rows)+1)
	// The account (#1167) goes above the header row, where the table
	// parser looks for the statement's IBAN.
	if ans.Account != nil {
		if a := strings.TrimSpace(fmt.Sprint(ans.Account)); a != "" && len(a) <= 64 {
			out = append(out, []string{"Hesap", a})
		}
	}
	for _, row := range ans.Rows {
		cells := make([]string, len(row))
		for k, c := range row {
			if c != nil {
				cells[k] = strings.TrimSpace(fmt.Sprint(c))
			}
		}
		out = append(out, cells)
	}
	return out, nil
}
