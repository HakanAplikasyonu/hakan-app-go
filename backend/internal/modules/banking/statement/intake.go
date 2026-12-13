package statement

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// Statements that arrive from outside the panel (WhatsApp, #1167) are
// imported at once when they can be trusted, and otherwise wait for the
// office in bank_statement_reviews:
//
//   - a photo or a scanned PDF is read page by page (ReadPhotoPages) and
//     checked like the panel's review step (ReviewPhotoPages). When every
//     balance adds up and the account is found it goes through the normal
//     import (account lookup, duplicate guard); else nothing is written and
//     the read pages wait ("kontrol bekliyor") for the "Ekstre fotoğrafını
//     kontrol edin" dialog;
//   - photos of the same chat that arrive while its statement waits are its
//     next pages, in arrival order (IntakeBurst);
//   - a text PDF, Excel or CSV file is imported as before; when its balance
//     breaks or its account is not found, its table waits the same way;
//   - the same file sent again is neither read nor imported twice.

// Intake statuses.
const (
	IntakeImported = "imported"
	IntakePending  = "pending"
	// IntakeReplayed: the same file came before; nothing was done.
	IntakeReplayed = "replayed"
)

// Review statuses (bank_statement_reviews.status).
const (
	ReviewPending   = "pending"
	ReviewImported  = "imported"
	ReviewDismissed = "dismissed"
)

// Why a statement waits for the office.
const (
	ReasonBalanceBreak = "BALANCE_BREAK"
	ReasonNoBalance    = "NO_BALANCE"
	ReasonRowErrors    = "ROW_ERRORS"
	ReasonNoAccount    = "NO_ACCOUNT"
	// ReasonUnreadable: the photo (or scanned PDF) could not be read at all
	// (no reader, statement AI off, no table). It is kept as it came; the
	// office reads it again from the panel.
	ReasonUnreadable = "UNREADABLE"
)

// IntakeBurst: a photo of the same chat within this many minutes of the
// waiting statement's last page is its next page.
const IntakeBurst = 10

// Intake sources (bank_statement_reviews.source).
const (
	SourceWhatsApp = "whatsapp"
	// SourceAsistan: a statement dropped into the HAKAN Asistan chat.
	SourceAsistan = "asistan"
)

// IntakeRequest is one received file.
type IntakeRequest struct {
	Request
	Source  string
	ChatKey string
	UserID  int64
}

// IntakeResult says what happened to the file.
type IntakeResult struct {
	Status string
	// Report: the import (IntakeImported).
	Report *Report
	// Review: the waiting (or earlier) statement; nil for a text file
	// imported directly.
	Review *PendingReview
}

// PendingReview is a statement that waits for the office (or one the
// intake recorded).
type PendingReview struct {
	UUID      uuid.UUID    `json:"uuid"`
	Source    string       `json:"source"`
	FileName  string       `json:"file_name"`
	Status    string       `json:"status"`
	Reason    string       `json:"reason"`
	Lines     int          `json:"lines"`
	Pages     int          `json:"page_count"`
	ImportID  *uuid.UUID   `json:"import_id"`
	CreatedAt time.Time    `json:"created_at"`
	Review    *PhotoReview `json:"review"`
	// HasFile: the unreadable file is kept (GET …/reviews/{uuid}/file).
	HasFile bool         `json:"has_file"`
	raw     [][][]string // the read pages
	row     int64        // the row id
}

func reviewOf(r db.BankStatementReview) (PendingReview, error) {
	var pages [][][]string
	if err := json.Unmarshal(r.Pages, &pages); err != nil {
		return PendingReview{}, fmt.Errorf("statement: review pages: %w", err)
	}
	out := PendingReview{UUID: r.Uuid, Source: r.Source, FileName: r.FileName, Status: r.Status, Reason: r.Reason,
		Lines: int(r.Lines), Pages: len(pages), CreatedAt: r.CreatedAt.Time, raw: pages, row: r.ID,
		// An unreadable file is always kept with its row (saveUnreadable).
		HasFile: r.Reason == ReasonUnreadable}
	if r.ImportID.Valid {
		id := uuid.UUID(r.ImportID.Bytes)
		out.ImportID = &id
	}
	return out, nil
}

// FileSHA is the hex SHA-256 of a received file.
func FileSHA(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// needsOffice: an import error the office fixes in the review dialog.
func needsOffice(err error) (string, bool) {
	var ue *UnknownAccountError
	var be *BalanceBreakError
	switch {
	case errors.As(err, &be):
		return ReasonBalanceBreak, true
	case errors.Is(err, ErrPDFBalance):
		return ReasonNoBalance, true
	case errors.Is(err, ErrAccountRequired), errors.As(err, &ue):
		return ReasonNoAccount, true
	}
	return "", false
}

// reviewReason is why read pages cannot be imported as they are; "" when
// every balance adds up and every row was read.
func reviewReason(rev PhotoReview) string {
	switch {
	case rev.Issue != nil && rev.Issue.Code == "NO_BALANCE":
		return ReasonNoBalance
	case rev.Issue != nil:
		return ReasonBalanceBreak
	case !rev.Balanced || !rev.HasBalance:
		return ReasonNoBalance
	case len(rev.RowErrors) > 0:
		return ReasonRowErrors
	}
	return ""
}

// PhotoTableData is the reviewed-table upload of pages.
func PhotoTableData(pages [][][]string) ([]byte, error) {
	return json.Marshal(PhotoTableDoc{Kind: PhotoTableKind, Pages: pages})
}

// Intake imports a received statement at once when it can be trusted;
// otherwise it waits for the office (see the package comment above).
func (im *Importer) Intake(ctx context.Context, req IntakeRequest) (IntakeResult, error) {
	if req.Source == "" {
		req.Source = SourceWhatsApp
	}
	q := database.QueriesFor(im.pool)
	sha := FileSHA(req.Data)
	prev, err := q.FindBankStatementReviewBySHA(ctx, db.FindBankStatementReviewBySHAParams{
		OrganizationID: req.OrganizationID, EngagementID: req.EngagementID, Sha256: sha})
	if err == nil {
		r, err := reviewOf(prev)
		if err != nil {
			return IntakeResult{}, err
		}
		return IntakeResult{Status: IntakeReplayed, Review: &r}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return IntakeResult{}, err
	}

	photo := photoMedia(req.Data) != ""
	if !photo {
		r := req.Request
		r.ReviewScanned = true
		rep, err := im.Import(ctx, r)
		if err == nil {
			return IntakeResult{Status: IntakeImported, Report: &rep}, nil
		}
		if !errors.Is(err, ErrScannedNeedsReview) {
			reason, ok := needsOffice(err)
			if !ok {
				return IntakeResult{}, err
			}
			// A text file whose balance breaks or whose account is not
			// found: its table waits for the office.
			tpls, terr := im.officeTemplates(ctx, req.OrganizationID)
			if terr != nil {
				return IntakeResult{}, err
			}
			rows, terr := readTable(Detect(req.FileName, req.Data), req.Data, tpls)
			pages := [][][]string{rows}
			if terr != nil || ValidatePhotoPages(pages) != nil {
				return IntakeResult{}, err
			}
			lines := 0
			if rev, rerr := ReviewPhotoPages(pages, tpls); rerr == nil {
				lines = rev.Lines
			}
			return im.savePending(ctx, q, req, nil, pages, []string{sha}, reason, lines)
		}
	}

	pages, err := im.ReadPhotoPages(ctx, PhotoReadRequest{OrganizationID: req.OrganizationID, TaxpayerID: req.TaxpayerID, Files: [][]byte{req.Data}})
	if errors.Is(err, ErrPhotoUnreadable) || errors.Is(err, ErrScannedPDF) {
		// Never lost: the file itself waits for the office.
		return im.saveUnreadable(ctx, q, req, sha)
	}
	if err != nil {
		return IntakeResult{}, err
	}
	shas := []string{sha}
	var open *db.BankStatementReview
	if photo && req.ChatKey != "" {
		o, err := q.FindOpenBankStatementReviewForChat(ctx, db.FindOpenBankStatementReviewForChatParams{
			OrganizationID: req.OrganizationID, EngagementID: req.EngagementID, Source: req.Source,
			ChatKey: req.ChatKey, WithinMinutes: IntakeBurst})
		switch {
		case err == nil:
			var before [][][]string
			if err := json.Unmarshal(o.Pages, &before); err != nil {
				return IntakeResult{}, fmt.Errorf("statement: review pages: %w", err)
			}
			if len(before)+len(pages) <= MaxPhotoPages {
				open = &o
				pages = append(before, pages...)
				shas = append(slices.Clone(o.FileSha256), sha)
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return IntakeResult{}, err
		}
	}
	tpls, err := im.officeTemplates(ctx, req.OrganizationID)
	if err != nil {
		return IntakeResult{}, err
	}
	rev, err := ReviewPhotoPages(pages, tpls)
	if err != nil {
		if open != nil {
			// The new page does not fit the waiting statement: it stays a
			// page of it, the office sees both.
			return im.savePending(ctx, q, req, open, pages, shas, ReasonRowErrors, 0)
		}
		return IntakeResult{}, err
	}
	if reason := reviewReason(rev); reason != "" {
		return im.savePending(ctx, q, req, open, pages, shas, reason, rev.Lines)
	}
	data, err := PhotoTableData(pages)
	if err != nil {
		return IntakeResult{}, err
	}
	r := req.Request
	r.Data = data
	rep, err := im.Import(ctx, r)
	if err != nil {
		reason, ok := needsOffice(err)
		if !ok {
			return IntakeResult{}, err
		}
		return im.savePending(ctx, q, req, open, pages, shas, reason, rev.Lines)
	}
	res, err := im.saveReview(ctx, q, req, open, pages, shas, ReviewImported, "", rev.Lines, &rep.ImportID)
	if err != nil {
		return IntakeResult{}, err
	}
	res.Status, res.Report = IntakeImported, &rep
	return res, nil
}

// saveUnreadable keeps a file that could not be read as a waiting
// statement without pages, with the file itself.
func (im *Importer) saveUnreadable(ctx context.Context, q *db.Queries, req IntakeRequest, sha string) (IntakeResult, error) {
	media := photoMedia(req.Data)
	if media == "" {
		media = "application/pdf"
	}
	var res IntakeResult
	err := database.BeginFunc(ctx, im.pool, func(tx pgx.Tx) error {
		tq := q.WithTx(tx)
		r, err := im.saveReview(ctx, tq, req, nil, [][][]string{}, []string{sha}, ReviewPending, ReasonUnreadable, 0, nil)
		if err != nil {
			return err
		}
		if err := tq.InsertBankStatementReviewFile(ctx, db.InsertBankStatementReviewFileParams{
			ReviewID: r.Review.row, OrganizationID: req.OrganizationID, EngagementID: req.EngagementID,
			FileName: req.FileName, ContentType: media, Data: req.Data,
		}); err != nil {
			return fmt.Errorf("statement: keep file: %w", err)
		}
		res = r
		return nil
	})
	if err != nil {
		return IntakeResult{}, err
	}
	res.Status = IntakePending
	return res, nil
}

// ReviewFile is a kept unreadable statement file.
type ReviewFile struct {
	Name, ContentType string
	Data              []byte
}

// ReviewFileOf answers the kept file of a waiting statement.
func (im *Importer) ReviewFileOf(ctx context.Context, organizationID, engagementID int64, id uuid.UUID) (ReviewFile, error) {
	f, err := database.QueriesFor(im.pool).GetBankStatementReviewFile(ctx, db.GetBankStatementReviewFileParams{
		OrganizationID: organizationID, EngagementID: engagementID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ReviewFile{}, ErrReviewNotFound
	}
	if err != nil {
		return ReviewFile{}, err
	}
	return ReviewFile{Name: f.FileName, ContentType: f.ContentType, Data: f.Data}, nil
}

func (im *Importer) savePending(ctx context.Context, q *db.Queries, req IntakeRequest, open *db.BankStatementReview, pages [][][]string, shas []string, reason string, lines int) (IntakeResult, error) {
	res, err := im.saveReview(ctx, q, req, open, pages, shas, ReviewPending, reason, lines, nil)
	res.Status = IntakePending
	return res, err
}

func (im *Importer) saveReview(ctx context.Context, q *db.Queries, req IntakeRequest, open *db.BankStatementReview, pages [][][]string, shas []string, status, reason string, lines int, importID *uuid.UUID) (IntakeResult, error) {
	raw, err := json.Marshal(pages)
	if err != nil {
		return IntakeResult{}, err
	}
	var imp pgtype.UUID
	if importID != nil {
		imp = pgtype.UUID{Bytes: *importID, Valid: true}
	}
	// Lines: at most MaxPhotoPages × maxPhotoRows; clamped for the column.
	n32 := int32(min(max(lines, 0), math.MaxInt32)) //nolint:gosec // clamped above
	var row db.BankStatementReview
	if open != nil {
		row, err = q.UpdateBankStatementReview(ctx, db.UpdateBankStatementReviewParams{
			FileSha256: shas, Pages: raw, Status: status, Reason: reason, Lines: n32, ImportID: imp,
			OrganizationID: req.OrganizationID, EngagementID: req.EngagementID, ID: open.ID})
	} else {
		var chat pgtype.Text
		if req.ChatKey != "" {
			chat = pgtype.Text{String: req.ChatKey, Valid: true}
		}
		var by pgtype.Int8
		if req.UserID > 0 {
			by = pgtype.Int8{Int64: req.UserID, Valid: true}
		}
		row, err = q.InsertBankStatementReview(ctx, db.InsertBankStatementReviewParams{
			OrganizationID: req.OrganizationID, EngagementID: req.EngagementID, TaxpayerID: req.TaxpayerID,
			Source: req.Source, ChatKey: chat, FileName: req.FileName, FileSha256: shas, Pages: raw,
			Status: status, Reason: reason, Lines: n32, ImportID: imp, CreatedBy: by})
	}
	if err != nil {
		return IntakeResult{}, fmt.Errorf("statement: save review: %w", err)
	}
	r, err := reviewOf(row)
	if err != nil {
		return IntakeResult{}, err
	}
	return IntakeResult{Review: &r}, nil
}

// MaxPendingReviews bounds the Banka page's list.
const MaxPendingReviews = 50

// PendingReviews are the engagement's statements that wait for the office,
// newest first, each checked again with the office's layouts.
func (im *Importer) PendingReviews(ctx context.Context, organizationID, engagementID int64) ([]PendingReview, error) {
	q := database.QueriesFor(im.pool)
	rows, err := q.ListBankStatementReviews(ctx, db.ListBankStatementReviewsParams{
		OrganizationID: organizationID, EngagementID: engagementID, Status: ReviewPending, Lim: MaxPendingReviews})
	if err != nil {
		return nil, err
	}
	tpls, err := im.officeTemplates(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	out := make([]PendingReview, 0, len(rows))
	for _, row := range rows {
		r, err := reviewOf(row)
		if err != nil {
			return nil, err
		}
		rev, err := ReviewPhotoPages(r.raw, tpls)
		if err != nil {
			// The table cannot be read as it is: the dialog still opens
			// with the pages, to be fixed by hand.
			rev = PhotoReview{Pages: r.raw, TotalIn: "0.00", TotalOut: "0.00"}
		}
		r.Review = &rev
		out = append(out, r)
	}
	return out, nil
}

// ErrReviewNotFound: no waiting statement with this id.
var ErrReviewNotFound = errors.New("statement: review not found or no longer waiting")

// CloseReview marks a waiting statement imported (with its import) or
// dismissed.
func (im *Importer) CloseReview(ctx context.Context, organizationID, engagementID int64, id uuid.UUID, status string, importID *uuid.UUID) error {
	if status != ReviewImported && status != ReviewDismissed {
		return fmt.Errorf("statement: bad review status %q", status)
	}
	var imp pgtype.UUID
	if importID != nil {
		imp = pgtype.UUID{Bytes: *importID, Valid: true}
	}
	n, err := database.QueriesFor(im.pool).CloseBankStatementReview(ctx, db.CloseBankStatementReviewParams{
		Status: status, ImportID: imp, OrganizationID: organizationID, EngagementID: engagementID, Uuid: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrReviewNotFound
	}
	return nil
}
