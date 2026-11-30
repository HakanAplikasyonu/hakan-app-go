package statement

import (
	"context"
	"errors"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
	aiusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
)

type fakePhoto struct {
	rows [][]string
	err  error
	got  PhotoRequest
}

func (f *fakePhoto) ReadTable(_ context.Context, in PhotoRequest) ([][]string, error) {
	f.got = in
	return f.rows, f.err
}

// A JPEG header is enough for photoMedia (uydurma veri).
var jpegPhoto = append([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0}, make([]byte, 64)...)

// #780 madde 5: fotoğraf ekstre AI ile tabloya çevrilir; yürüyen bakiye
// satır satır tutarsa hareketler okunur, tutmazsa hiçbiri aktarılmaz.
func TestReadPhotoStatement(t *testing.T) {
	if photoMedia(jpegPhoto) != "image/jpeg" || photoMedia([]byte("%PDF-1.4")) != "" {
		t.Fatal("photo detection")
	}
	good := [][]string{
		{"Tarih", "Açıklama", "Tutar", "Bakiye"},
		{"01.10.2026", "EFT GELEN ORNEK TIC", "1.000,00", "11.000,00"},
		{"02.10.2026", "KIRA ODEMESI", "-2.500,00", "8.500,00"},
	}
	ph := &fakePhoto{rows: good}
	im := (&Importer{}).WithPhotoReader(ph)
	sts, err := im.readPhoto(context.Background(), Request{TaxpayerID: 7, Data: jpegPhoto}, "image/jpeg", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sts) != 1 || len(sts[0].Lines) != 2 || sts[0].Format != FormatPhoto || ph.got.MediaType != "image/jpeg" || ph.got.TaxpayerID != 7 {
		t.Fatalf("statement %+v / %+v", sts, ph.got)
	}

	// A misread amount breaks the running balance: nothing is imported.
	bad := [][]string{good[0], good[1], {"02.10.2026", "KIRA ODEMESI", "-2.300,00", "8.500,00"}}
	ph.rows = bad
	if _, err := im.readPhoto(context.Background(), Request{Data: jpegPhoto}, "image/jpeg", nil); !errors.Is(err, ErrPDFBalance) {
		t.Fatalf("balance mismatch: %v", err)
	}
	// No balance column: not verifiable.
	ph.rows = [][]string{{"Tarih", "Açıklama", "Tutar"}, {"01.10.2026", "EFT", "1.000,00"}}
	if _, err := im.readPhoto(context.Background(), Request{Data: jpegPhoto}, "image/jpeg", nil); !errors.Is(err, ErrPDFBalance) {
		t.Fatalf("no balance: %v", err)
	}
	ph.err = errors.New("busy")
	if _, err := im.readPhoto(context.Background(), Request{Data: jpegPhoto}, "image/jpeg", nil); !errors.Is(err, ErrPhotoUnreadable) {
		t.Fatalf("reader error: %v", err)
	}
	if _, err := (&Importer{}).readPhoto(context.Background(), Request{Data: jpegPhoto}, "image/jpeg", nil); !errors.Is(err, ErrPhotoUnreadable) {
		t.Fatalf("no reader: %v", err)
	}
}

type photoAI struct {
	calls  []aiusecase.Call
	answer string
}

func (f *photoAI) Enabled() bool { return true }
func (f *photoAI) Complete(_ context.Context, c aiusecase.Call) (aiusecase.Result, error) {
	f.calls = append(f.calls, c)
	return aiusecase.Result{Message: provider.Message{Role: provider.RoleAssistant, Content: []provider.Block{provider.TextBlock(f.answer)}}}, nil
}

func TestAIPhotoReader(t *testing.T) {
	ai := &photoAI{answer: "Tablo:\n" + `{"rows":[["Tarih","Açıklama","Tutar","Bakiye"],["01.10.2026","EFT",1000,null]]}`}
	rows, err := NewAIPhotoReader(ai).ReadTable(context.Background(), PhotoRequest{OrganizationID: 1, TaxpayerID: 2, MediaType: "image/jpeg", Data: jpegPhoto})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1][2] != "1000" || rows[1][3] != "" {
		t.Fatalf("rows %q", rows)
	}
	c := ai.calls[0]
	if c.Purpose != PurposePhoto || c.Messages[0].Content[0].Type != provider.BlockImage || c.TaxpayerID == nil || *c.TaxpayerID != 2 {
		t.Fatalf("call %+v", c)
	}
	for _, bad := range []string{"no json", `{"rows":[["Tarih"]]}`, `{"rows":"x"}`} {
		if _, err := parsePhotoAnswer(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
