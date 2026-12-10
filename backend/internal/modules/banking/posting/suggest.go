package posting

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
)

// Posting sources (bank_transaction_postings.source).
const (
	SourceAlias               = "alias"
	SourceCounterpartyAccount = "counterparty_account"
	SourceInvoiceMatch        = "invoice_match"
	SourceKindDefault         = "kind_default"
	SourceManual              = "manual"
)

// DefaultBankAccount is the bank side of a movement whose cash box has no
// ledger account yet (bank_ledger_accounts).
const DefaultBankAccount = "102"

// kindDefault is the usual counter account of a classified movement
// (Tek Düzen Hesap Planı). Own transfers and FX trades have none: their
// counter account is the other bank account, which only the accountant
// knows; a bare "102" would book the bank against itself (102 borç / 102
// alacak in one entry). conf is the most the default may claim; the
// classification's own confidence lowers it. dir: the only direction the
// default holds for ("" both): money coming in is never a bank fee, rent,
// salary or tax payment, whatever the movement was once classified as
// (#1167).
type kindDefault struct {
	code, name string
	conf       float64
	dir        banking.Direction
}

var (
	dirIn  = banking.DirIn
	dirOut = banking.DirOut
)

var kindDefaults = map[banking.Detail]kindDefault{
	banking.DetailCustomerCollection: {"120", "Alıcılar", 0.40, ""},
	banking.DetailSupplierPayment:    {"320", "Satıcılar", 0.40, ""},
	banking.DetailBankFee:            {"780", "Finansman giderleri", 0.75, dirOut},
	banking.DetailCommission:         {"780", "Finansman giderleri", 0.75, dirOut},
	banking.DetailBSMV:               {"780", "Finansman giderleri", 0.75, dirOut},
	banking.DetailInterestExpense:    {"780", "Finansman giderleri", 0.75, dirOut},
	banking.DetailInterestIncome:     {"642", "Faiz gelirleri", 0.75, dirIn},
	banking.DetailWithholdingTax:     {"193", "Peşin ödenen vergiler ve fonlar", 0.70, dirOut},
	banking.DetailLoanPrincipal:      {"300", "Banka kredileri", 0.70, dirOut},
	banking.DetailLoanDisbursement:   {"300", "Banka kredileri", 0.70, dirIn},
	banking.DetailTaxPayment:         {"360", "Ödenecek vergi ve fonlar", 0.70, dirOut},
	banking.DetailSGKPayment:         {"361", "Ödenecek sosyal güvenlik kesintileri", 0.75, dirOut},
	banking.DetailSalaryPayment:      {"335", "Personele borçlar", 0.75, dirOut},
	banking.DetailRentPayment:        {"770", "Genel yönetim giderleri", 0.55, dirOut},
	banking.DetailUtilityPayment:     {"770", "Genel yönetim giderleri", 0.55, dirOut},
	banking.DetailPOSSettlement:      {"108", "Diğer hazır değerler", 0.60, dirIn},
	banking.DetailPOSCommission:      {"780", "Finansman giderleri", 0.65, dirOut},
	banking.DetailInsurancePayment:   {"770", "Genel yönetim giderleri", 0.55, dirOut},
	banking.DetailVehicleToll:        {"770", "Genel yönetim giderleri", 0.55, dirOut},
	banking.DetailCashDeposit:        {"100", "Kasa", 0.70, dirIn},
	banking.DetailCashWithdrawal:     {"100", "Kasa", 0.70, dirOut},
	banking.DetailPrivate:            {"331", "Ortaklara borçlar", 0.50, ""},
}

// defaultFor is the kind default of a detail for the movement's direction;
// none when the default only holds for the other direction.
func defaultFor(detail banking.Detail, dir banking.Direction) (kindDefault, bool) {
	d, ok := kindDefaults[detail]
	if !ok || (d.dir != "" && dir != "" && d.dir != dir) {
		return kindDefault{}, false
	}
	return d, true
}

// cardPayment is the counter account of a credit card payment (KK_ODEMESI).
var cardPayment = kindDefault{"309", "Diğer mali borçlar (kredi kartı)", 0.60, dirOut}

// cariDetails: movements whose counter account is the counterparty's cari.
var cariDetails = map[banking.Detail]bool{
	banking.DetailCustomerCollection: true, banking.DetailSupplierPayment: true, banking.DetailUnknown: true,
	banking.DetailRentPayment: true, banking.DetailUtilityPayment: true,
}

// DefaultCounterAccount is the usual counter account of a movement type
// for its direction (kindDefaults), else the cari main account by direction
// (120 incoming, 320 outgoing). The Luca list export writes it for a
// movement without an account and marks the line "kontrol edin".
func DefaultCounterAccount(detail banking.Detail, dir banking.Direction) string {
	if d, ok := defaultFor(detail, dir); ok {
		return d.code
	}
	if dir == banking.DirIn {
		return "120"
	}
	return "320"
}

// Movement is what the suggestion needs of a bank transaction.
type Movement struct {
	ID             int64
	Direction      banking.Direction
	Amount         decimal.Decimal
	Description    string
	Counterparty   Counterparty
	Kind           banking.Kind
	Detail         banking.Detail
	KindConfidence *decimal.Decimal
	// MatchedTaxID: VKN / TCKN of the invoice the movement is matched to.
	MatchedTaxID string
	MatchedName  string
}

// Suggestion is the proposed counter account of a movement.
type Suggestion struct {
	AccountCode string
	AccountName string
	Confidence  decimal.Decimal
	Source      string
	Reason      string
	AliasID     int64
	// Marketplace: the channel key when the marketplace table chose it.
	Marketplace string
	// NeedsSubAccount: AccountCode is a group (main) account; the
	// accountant picks the sub account before approving (#1167).
	NeedsSubAccount bool
}

// conflictPrefix starts the reason of an invoice cari chosen over a
// disagreeing alias (ReasonInvoiceCariConflict reads it).
const conflictPrefix = "Çakışma: "

// subAccountNote ends the reason of a group account suggestion.
const subAccountNote = "ana hesap, alt hesap seçilmeli"

// Confidence caps (#1167): a conflict between the matched invoice's cari
// and the alias memory, and a group account, never pass a review threshold.
var (
	conflictConfidence = decimal.RequireFromString("0.70")
	groupConfidence    = decimal.RequireFromString("0.40")
)

// Suggest proposes the counter account: the matched invoice's cari (it
// wins over a disagreeing alias, flagged as a conflict), the alias memory,
// the cari hafızası by the movement's VKN / TCKN, the marketplace channel
// named in an incoming movement's description (banking.Marketplaces), then
// the usual account of the movement's type for its direction. A group
// account (bare 120 / 320 …) is shown with its own name and a low
// confidence: it is never approved as is. nil: nothing to propose.
func Suggest(ctx context.Context, q *db.Queries, sub Subject, m Movement) (*Suggestion, error) {
	s, err := suggest(ctx, q, sub, m)
	if err != nil || s == nil {
		return s, err
	}
	group, name, err := NeedsSubAccount(ctx, q, sub, s.AccountCode)
	if err != nil {
		return nil, err
	}
	if group {
		s.NeedsSubAccount = true
		s.AccountName = firstNonEmpty(name, s.AccountName)
		if s.Confidence.GreaterThan(groupConfidence) {
			s.Confidence = groupConfidence
		}
		if !strings.Contains(s.Reason, subAccountNote) {
			s.Reason += "; " + subAccountNote
		}
	}
	return s, nil
}

func cariMainOf(dir banking.Direction) string {
	if dir == banking.DirIn {
		return "120"
	}
	return "320"
}

// rememberedCari is the cari hafızası row of a VKN / TCKN under main.
func rememberedCari(ctx context.Context, q *db.Queries, sub Subject, taxID, main string) (*db.GetCounterpartyAccountRow, error) {
	vkn, tckn := banking.SplitTaxID(taxID)
	if vkn+tckn == "" {
		return nil, nil
	}
	row, err := q.GetCounterpartyAccount(ctx, db.GetCounterpartyAccountParams{
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, CounterpartyTaxID: vkn + tckn, MainCode: main,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func suggest(ctx context.Context, q *db.Queries, sub Subject, m Movement) (*Suggestion, error) {
	var alias *Suggestion
	if a, err := Resolve(ctx, q, sub, m.Counterparty); err != nil {
		return nil, err
	} else if a != nil {
		alias = &Suggestion{AccountCode: a.Alias.AccountCode, AccountName: a.Alias.AccountName, Confidence: a.Confidence,
			Source: SourceAlias, Reason: a.Reason, AliasID: a.Alias.ID}
	}
	if cariDetails[m.Detail] {
		main := cariMainOf(m.Direction)
		// The matched invoice names the firm: its cari beats the memory of
		// the bank name, which may have learned a wrong account.
		inv, err := rememberedCari(ctx, q, sub, m.MatchedTaxID, main)
		if err != nil {
			return nil, err
		}
		if inv != nil {
			who := firstNonEmpty(inv.AccountName, m.MatchedName, m.MatchedTaxID)
			switch {
			case alias != nil && alias.AccountCode == inv.AccountCode:
				return alias, nil
			case alias != nil:
				reason := fmt.Sprintf("%seşleşen faturanın carisi %s %s, takma ad %s diyor; faturanınki önerildi",
					conflictPrefix, inv.AccountCode, who, alias.AccountCode)
				return &Suggestion{AccountCode: inv.AccountCode, AccountName: inv.AccountName,
					Confidence: conflictConfidence, Source: SourceInvoiceMatch, Reason: reason}, nil
			}
			return &Suggestion{AccountCode: inv.AccountCode, AccountName: inv.AccountName,
				Confidence: decimal.RequireFromString("0.88"), Source: SourceInvoiceMatch,
				Reason: fmt.Sprintf("Eşleşen faturanın carisi: %s → %s", who, inv.AccountCode)}, nil
		}
		if alias != nil {
			return alias, nil
		}
		taxID := KeysOf(m.Counterparty).TaxID
		row, err := rememberedCari(ctx, q, sub, taxID, main)
		if err != nil {
			return nil, err
		}
		if row != nil {
			return &Suggestion{AccountCode: row.AccountCode, AccountName: row.AccountName,
				Confidence: decimal.RequireFromString("0.85"), Source: SourceCounterpartyAccount,
				Reason: fmt.Sprintf("VKN/TCKN ile cari hafızası: %s → %s", firstNonEmpty(row.AccountName, taxID), row.AccountCode)}, nil
		}
		// A marketplace payout (Trendyol, Hepsiburada …) goes to the
		// channel's cari, not to a customer. The office's own alias / rule
		// and a cari found by VKN come first.
		if m.Direction == banking.DirIn {
			if hit, ok := banking.DetectMarketplace(m.Description); ok {
				plan, err := cariPlan(ctx, q, sub, main)
				if err != nil {
					return nil, err
				}
				s := MarketplaceSuggestion(hit, main, plan)
				return &s, nil
			}
		}
	} else if alias != nil {
		return alias, nil
	}
	d, ok := defaultFor(m.Detail, m.Direction)
	if m.Kind == banking.KindKKOdemesi {
		// A credit card payment is classified as an own transfer, but its
		// counter account is the card debt, not another bank account.
		d, ok = cardPayment, true
	}
	if !ok {
		return nil, nil
	}
	conf := decimal.NewFromFloat(d.conf)
	if m.KindConfidence != nil {
		if m.KindConfidence.LessThan(conf) {
			conf = *m.KindConfidence
		}
	} else {
		conf = conf.Mul(decimal.RequireFromString("0.8"))
	}
	label := detailLabel(m.Detail)
	if m.Kind == banking.KindKKOdemesi {
		label = "kredi kartı ödemesi"
	}
	reason := fmt.Sprintf("İşlem türü (%s): %s %s", label, d.code, d.name)
	if d.code == "120" || d.code == "320" {
		reason += "; carisi bulunamadı"
	}
	// A bare cari main account keeps its own name ("Alıcılar"), never the
	// counterparty's: the name would pass it off as that firm's sub account.
	return &Suggestion{AccountCode: d.code, AccountName: d.name, Confidence: conf.Round(4), Source: SourceKindDefault, Reason: reason}, nil
}

var detailLabels = map[banking.Detail]string{
	banking.DetailCustomerCollection: "müşteri tahsilatı", banking.DetailSupplierPayment: "satıcı ödemesi",
	banking.DetailOwnTransfer: "hesaplar arası virman", banking.DetailBankFee: "banka masrafı",
	banking.DetailCommission: "komisyon", banking.DetailBSMV: "BSMV", banking.DetailInterestExpense: "faiz gideri",
	banking.DetailInterestIncome: "faiz geliri", banking.DetailWithholdingTax: "stopaj",
	banking.DetailLoanPrincipal: "kredi ödemesi", banking.DetailLoanDisbursement: "kredi kullanımı",
	banking.DetailTaxPayment: "vergi ödemesi", banking.DetailSGKPayment: "SGK ödemesi",
	banking.DetailSalaryPayment: "maaş ödemesi", banking.DetailRentPayment: "kira ödemesi",
	banking.DetailUtilityPayment: "fatura ödemesi", banking.DetailPOSSettlement: "POS tahsilatı",
	banking.DetailPOSCommission: "POS komisyonu", banking.DetailInsurancePayment: "sigorta ödemesi",
	banking.DetailVehicleToll: "HGS/OGS", banking.DetailFXTrade: "döviz alım satımı",
	banking.DetailCashDeposit: "nakit yatırma", banking.DetailCashWithdrawal: "nakit çekme",
	banking.DetailPrivate: "özel harcama",
}

func detailLabel(d banking.Detail) string {
	if l, ok := detailLabels[d]; ok {
		return l
	}
	return string(d)
}

// Reason codes of a proposed account (#39 denetim).
const (
	ReasonManual      = "MANUAL"
	ReasonAlias       = "ALIAS"
	ReasonInvoiceCari = "INVOICE_CARI"
	// ReasonInvoiceCariConflict: the matched invoice's cari was proposed
	// over a disagreeing alias (#1167).
	ReasonInvoiceCariConflict = "INVOICE_CARI_CONFLICT"
	ReasonTaxIDCari           = "TAX_ID_CARI"
	ReasonKindDefault         = "KIND_DEFAULT"
	ReasonKindPickSub         = "KIND_DEFAULT_PICK_SUB"
	ReasonMarketplace         = "MARKETPLACE"
	ReasonOtherSuggest        = "OTHER"
)

// ReasonCodeFor is ReasonCodeOf for a stored posting of a movement with
// this description (the marketplace table is read from it).
func ReasonCodeFor(source, accountCode, reason, description string) string {
	return ReasonCodeOf(source, accountCode, reason, marketplaceNote(source, reason, description, accountCode) != nil)
}

// ReasonCodeOf names why an account was proposed from the suggestion's
// source (and its stored reason): the screen shows it with the account
// code and name. A kind default on a bare 120 / 320 asks for the sub
// account. An empty source (nothing proposed) has no code.
func ReasonCodeOf(source, accountCode, reason string, marketplace bool) string {
	switch {
	case source == "":
		return ""
	case marketplace:
		return ReasonMarketplace
	case source == SourceManual:
		return ReasonManual
	case source == SourceAlias:
		return ReasonAlias
	case source == SourceInvoiceMatch && strings.HasPrefix(reason, conflictPrefix):
		return ReasonInvoiceCariConflict
	case source == SourceInvoiceMatch:
		return ReasonInvoiceCari
	case source == SourceCounterpartyAccount:
		return ReasonTaxIDCari
	case source == SourceKindDefault && (accountCode == "120" || accountCode == "320"):
		return ReasonKindPickSub
	case source == SourceKindDefault:
		return ReasonKindDefault
	}
	return ReasonOtherSuggest
}
