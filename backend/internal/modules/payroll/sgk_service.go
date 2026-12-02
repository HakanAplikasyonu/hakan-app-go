package payroll

// SGK hizmet listesi (APHB / MUHSGK hizmet bildirimi): dönem bordrosundan
// her personel için bir hizmet satırı. Bordroda olmayan bildirge alanları
// (belge türü, eksik gün nedeni, meslek kodu, kanun no, çıkış kodu,
// ikramiye) sgk_service_entries'te durur; satır yoksa varsayılanlar
// geçerlidir.
//
// Tam TCKN employee_national_ids'te alan şifrelemesiyle mühürlüdür
// (secrets.PurposeEmployeeNationalID). Liste ve API yalnızca maskeli hâli
// döndürür; mühür yalnızca dosya üretiminde (ExportServiceList) açılır.
// TCKN hiçbir hata metnine ya da loga yazılmaz.
//
// Dosya ara biçimdir (Excel / CSV); e-Bildirge'ye gönderim yoktur. Resmî
// toplu yükleme biçimi kaynakla doğrulanmalı.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/secrets"
)

// ErrServiceIncomplete: the service list has blocking findings; the file
// is not produced until they are fixed.
var ErrServiceIncomplete = errors.New("payroll: the SGK service list has blocking findings")

// Service list issue codes.
const (
	IssueSGKNationalIDMissing   = "SGK_NATIONAL_ID_MISSING"
	IssueSGKMissingDayReason    = "SGK_MISSING_DAY_REASON"
	IssueSGKPremiumDaysInvalid  = "SGK_PREMIUM_DAYS_INVALID"
	IssueSGKBonusOverPEK        = "SGK_BONUS_OVER_PEK"
	IssueSGKExitCodeMissing     = "SGK_EXIT_CODE_MISSING"
	IssueSGKOccupationMissing   = "SGK_OCCUPATION_MISSING"
	IssueSGKReasonWithoutMissed = "SGK_REASON_WITHOUT_MISSING_DAYS"
)

// Severities: an error blocks the file, a warning does not.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// ServiceIssue is a finding of one service line.
type ServiceIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// ServiceLine is one employee of the service list. The national id is
// masked; NationalIDStored tells whether the full (sealed) value is known.
type ServiceLine struct {
	Row              int             `json:"row"`
	EmployeeUUID     *uuid.UUID      `json:"employee_uuid"`
	FullName         string          `json:"full_name"`
	NationalIDMasked *string         `json:"national_id_masked"`
	NationalIDStored bool            `json:"national_id_stored"`
	DocumentType     string          `json:"document_type"`
	IncentiveLaw     string          `json:"incentive_law"`
	PremiumDays      int32           `json:"premium_days"`
	ExpectedDays     int32           `json:"expected_days"`
	MissingDays      int32           `json:"missing_days"`
	MissingDayReason *string         `json:"missing_day_reason"`
	Earnings         decimal.Decimal `json:"earnings"`
	Bonus            decimal.Decimal `json:"bonus"`
	PEK              decimal.Decimal `json:"pek"`
	HireDay          *int32          `json:"hire_day"`
	ExitDay          *int32          `json:"exit_day"`
	ExitCode         *string         `json:"exit_code"`
	OccupationCode   *string         `json:"occupation_code"`
	Issues           []ServiceIssue  `json:"issues"`
}

// ServiceTotals sums the list.
type ServiceTotals struct {
	Employees   int32           `json:"employees"`
	PremiumDays int64           `json:"premium_days"`
	PEK         decimal.Decimal `json:"pek"`
	Bonus       decimal.Decimal `json:"bonus"`
}

// ServiceList is the period's service list.
type ServiceList struct {
	Period     string        `json:"period"`
	HasPayroll bool          `json:"has_payroll"`
	Lines      []ServiceLine `json:"lines"`
	Totals     ServiceTotals `json:"totals"`
	Errors     int           `json:"errors"`
	Warnings   int           `json:"warnings"`
	Ready      bool          `json:"ready"`
	Catalog    Catalog       `json:"catalog"`
}

// ServiceEntry holds the declaration fields a payroll does not carry.
type ServiceEntry struct {
	DocumentType     string
	MissingDayReason string
	OccupationCode   string
	IncentiveLaw     string
	ExitCode         string
	Bonus            decimal.Decimal
}

// serviceSource is one payroll line with what the list needs.
type serviceSource struct {
	Row              int
	EmployeeUUID     *uuid.UUID
	Name             string
	Masked           string
	NationalIDStored bool
	DaysWorked       *int32
	SGKBase          decimal.Decimal
	Hire, Exit       *time.Time
	Entry            ServiceEntry
}

// employedSpan is the calendar days of the period the employee was
// employed (hire and exit days included) and whether that is the whole
// month.
func employedSpan(period time.Time, hire, exit *time.Time) (days int32, whole bool) {
	first := period
	last := period.AddDate(0, 1, -1)
	start, end := first, last
	if hire != nil && hire.After(first) {
		start = *hire
	}
	if exit != nil && exit.Before(last) {
		end = *exit
	}
	if end.Before(start) {
		return 0, false
	}
	return int32(end.Sub(start).Hours()/24) + 1, start.Equal(first) && end.Equal(last) //nolint:gosec // at most 31
}

// expectedDays is the premium days of an employee with no unpaid days
// (GİB 1003A MUHSGK kılavuzu 4.2.12): a whole month is 30 days whatever
// its length (28, 29 or 31); a month with an entry or exit is counted by
// calendar days, entry and exit days included (19 Mart girişi: 13 gün;
// 17-27 Mart: 11 gün; 19 Şubat çıkışı: 19 gün), capped at 30.
func expectedDays(period time.Time, hire, exit *time.Time) int32 {
	d, whole := employedSpan(period, hire, exit)
	if whole || d > 30 {
		return 30
	}
	return d
}

// missingDays is the unpaid days behind premiumDays (kılavuz 4.2.12.5):
// premium days are the calendar days employed minus the unpaid days, so
// the unpaid days are the calendar days minus the premium days, not
// 30 minus them (Şubat 2020, 10 gün ücretsiz izin: 29 - 10 = 19 prim
// günü; Mart, 9 gün: 31 - 9 = 22). A whole month paid in full is 30 days
// with no missing day.
func missingDays(period time.Time, hire, exit *time.Time, premiumDays int32) int32 {
	if premiumDays >= expectedDays(period, hire, exit) {
		return 0
	}
	span, _ := employedSpan(period, hire, exit)
	if d := span - premiumDays; d > 0 {
		return d
	}
	return 0
}

func dayIn(period time.Time, t *time.Time) *int32 {
	if t == nil || t.Year() != period.Year() || t.Month() != period.Month() {
		return nil
	}
	d := int32(t.Day()) //nolint:gosec // 1..31
	return &d
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// BuildServiceLine computes one service line and its findings.
func BuildServiceLine(period time.Time, src serviceSource) ServiceLine {
	e := src.Entry
	if e.DocumentType == "" {
		e.DocumentType = DefaultDocumentType
	}
	if e.IncentiveLaw == "" {
		e.IncentiveLaw = DefaultIncentiveLaw
	}
	l := ServiceLine{
		Row: src.Row, EmployeeUUID: src.EmployeeUUID, FullName: src.Name, NationalIDMasked: strPtr(src.Masked),
		NationalIDStored: src.NationalIDStored, DocumentType: e.DocumentType, IncentiveLaw: e.IncentiveLaw,
		ExpectedDays: expectedDays(period, src.Hire, src.Exit), Bonus: e.Bonus.Round(2), PEK: src.SGKBase.Round(2),
		HireDay: dayIn(period, src.Hire), ExitDay: dayIn(period, src.Exit),
		ExitCode: strPtr(e.ExitCode), OccupationCode: strPtr(e.OccupationCode), Issues: []ServiceIssue{},
	}
	l.PremiumDays = l.ExpectedDays
	if src.DaysWorked != nil {
		l.PremiumDays = *src.DaysWorked
	}
	l.Earnings = l.PEK.Sub(l.Bonus)
	l.MissingDays = missingDays(period, src.Hire, src.Exit, l.PremiumDays)
	add := func(code, sev, msg string) { l.Issues = append(l.Issues, ServiceIssue{code, sev, msg}) }
	if !src.NationalIDStored {
		add(IssueSGKNationalIDMissing, SeverityError,
			"Tam TCKN kayıtlı değil: bordroyu TCKN sütunuyla yeniden yükleyin ya da personel kartına TCKN girin")
	}
	switch {
	case l.PremiumDays < 0 || l.PremiumDays > 30:
		add(IssueSGKPremiumDaysInvalid, SeverityError, "Prim günü 0 ile 30 arasında olmalı")
	case l.PremiumDays < l.ExpectedDays && l.MissingDays == 0:
		// Tam Şubat'ta 28 / 29 gün: ay ücretsiz gün olmadan çalışıldıysa
		// 30, ücretsiz gün varsa takvim gününden düşülür.
		add(IssueSGKPremiumDaysInvalid, SeverityError,
			"Ayın tamamı çalışıldıysa prim günü 30 olmalı; ücretsiz gün varsa ayın takvim gününden düşülür")
	}
	switch {
	case l.MissingDays > 0 && e.MissingDayReason == "":
		add(IssueSGKMissingDayReason, SeverityError,
			fmt.Sprintf("%d gün eksik: eksik gün nedeni seçilmeli", l.MissingDays))
	case l.MissingDays > 0:
		l.MissingDayReason = strPtr(e.MissingDayReason)
	case e.MissingDayReason != "":
		add(IssueSGKReasonWithoutMissed, SeverityWarning, "Eksik gün yok; seçilen eksik gün nedeni dosyaya yazılmaz")
	}
	if l.Bonus.GreaterThan(l.PEK) {
		add(IssueSGKBonusOverPEK, SeverityError, "İkramiye prime esas kazançtan büyük olamaz")
	}
	if l.ExitDay != nil && e.ExitCode == "" {
		add(IssueSGKExitCodeMissing, SeverityWarning, "Dönem içinde işten çıkış var: çıkış kodu girilmeli")
	}
	if e.OccupationCode == "" {
		add(IssueSGKOccupationMissing, SeverityWarning, "Meslek kodu girilmemiş")
	}
	return l
}

// BuildServiceList computes the list of a period from its payroll lines.
func BuildServiceList(period string, hasPayroll bool, srcs []serviceSource) (ServiceList, error) {
	p, err := time.Parse("2006-01", period)
	if err != nil {
		return ServiceList{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	out := ServiceList{Period: period, HasPayroll: hasPayroll, Lines: make([]ServiceLine, 0, len(srcs)), Catalog: SGKCatalog()}
	out.Totals.PEK, out.Totals.Bonus = decimal.Zero, decimal.Zero
	for _, src := range srcs {
		l := BuildServiceLine(p, src)
		for _, is := range l.Issues {
			if is.Severity == SeverityError {
				out.Errors++
			} else {
				out.Warnings++
			}
		}
		out.Totals.Employees++
		out.Totals.PremiumDays += int64(l.PremiumDays)
		out.Totals.PEK = out.Totals.PEK.Add(l.PEK)
		out.Totals.Bonus = out.Totals.Bonus.Add(l.Bonus)
		out.Lines = append(out.Lines, l)
	}
	out.Ready = hasPayroll && len(out.Lines) > 0 && out.Errors == 0
	return out, nil
}

// ---- national id (sealed) ----

type nationalIDPayload struct {
	TCKN string `json:"tckn"`
}

// sealNationalID seals the full TCKN with the field cipher.
func sealNationalID(tckn string) ([]byte, error) {
	plain, err := json.Marshal(nationalIDPayload{TCKN: tckn})
	if err != nil {
		return nil, err
	}
	return secrets.SealField(secrets.PurposeEmployeeNationalID, plain)
}

// openNationalID opens a sealed TCKN and checks it against the employee's
// digest. The error never carries the value.
func (s *Service) openNationalID(taxpayerID int64, sealed []byte, digest string) (string, error) {
	plain, err := secrets.OpenField(secrets.PurposeEmployeeNationalID, sealed)
	if err != nil {
		return "", fmt.Errorf("payroll: national id cannot be opened: %w", err)
	}
	var p nationalIDPayload
	if err := json.Unmarshal(plain, &p); err != nil {
		return "", errors.New("payroll: national id payload is not valid")
	}
	id, ok := NationalID(p.TCKN)
	if !ok || s.digest.Digest(taxpayerID, id) != digest {
		return "", errors.New("payroll: national id does not match the employee")
	}
	return id, nil
}

// storeNationalID keeps the sealed TCKN of an employee: in = nil leaves it,
// "" removes it, a TCKN replaces it. The caller has validated the value.
func (s *Service) storeNationalID(ctx context.Context, q *db.Queries, taxpayerID, employeeID int64, in *string) error {
	if in == nil {
		return nil
	}
	if strings.TrimSpace(*in) == "" {
		return q.DeleteEmployeeNationalID(ctx, db.DeleteEmployeeNationalIDParams{TaxpayerID: taxpayerID, EmployeeID: employeeID})
	}
	id, ok := NationalID(*in)
	if !ok {
		return fmt.Errorf("%w: national_id is not a valid TCKN", ErrInvalid)
	}
	sealed, err := sealNationalID(id)
	if err != nil {
		return err
	}
	return q.UpsertEmployeeNationalID(ctx, db.UpsertEmployeeNationalIDParams{
		TaxpayerID: taxpayerID, EmployeeID: employeeID, NationalIDDigest: s.digest.Digest(taxpayerID, id), Sealed: sealed,
	})
}

// ---- service list ----

func timePtr(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := d.Time
	return &t
}

func (s *Service) serviceRows(ctx context.Context, taxpayerID int64, period string) ([]db.ListSgkServiceLinesRow, bool, error) {
	if !periodRe.MatchString(period) {
		return nil, false, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	rows, err := s.q.ListSgkServiceLines(ctx, db.ListSgkServiceLinesParams{TaxpayerID: taxpayerID, Period: period})
	if err != nil {
		return nil, false, err
	}
	if len(rows) > 0 {
		return rows, true, nil
	}
	_, err = s.q.GetPayrollRunByPeriod(ctx, db.GetPayrollRunByPeriodParams{TaxpayerID: taxpayerID, Period: period})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return rows, false, nil
	case err != nil:
		return nil, false, err
	}
	return rows, true, nil
}

func sourceOf(r db.ListSgkServiceLinesRow) serviceSource {
	src := serviceSource{
		Row: int(r.LineNo), Name: r.EmployeeName, SGKBase: dec(r.SgkBase),
		Hire: timePtr(r.HireDate), Exit: timePtr(r.ExitDate),
		NationalIDStored: r.EmployeeID.Valid && len(r.NationalIDSealed) > 0 && r.NationalIDCurrent,
		Entry: ServiceEntry{
			DocumentType: strings.TrimSpace(r.DocumentType.String), MissingDayReason: strings.TrimSpace(r.MissingDayReason.String),
			OccupationCode: r.OccupationCode.String, IncentiveLaw: strings.TrimSpace(r.IncentiveLaw.String),
			ExitCode: strings.TrimSpace(r.ExitCode.String), Bonus: dec(r.Bonus),
		},
	}
	if r.EmployeeUuid.Valid {
		id := uuid.UUID(r.EmployeeUuid.Bytes)
		src.EmployeeUUID = &id
	}
	switch {
	case r.NationalIDMasked.Valid:
		src.Masked = r.NationalIDMasked.String
	case r.LineNationalIDMasked.Valid:
		src.Masked = r.LineNationalIDMasked.String
	}
	if r.DaysWorked.Valid {
		d := r.DaysWorked.Int32
		src.DaysWorked = &d
	}
	return src
}

// ServiceList returns the period's service list (masked national ids).
func (s *Service) ServiceList(ctx context.Context, taxpayerID int64, period string) (ServiceList, error) {
	rows, has, err := s.serviceRows(ctx, taxpayerID, period)
	if err != nil {
		return ServiceList{}, err
	}
	srcs := make([]serviceSource, len(rows))
	for i, r := range rows {
		srcs[i] = sourceOf(r)
	}
	return BuildServiceList(period, has, srcs)
}

// ServiceEntryInput patches the declaration fields of one employee in a
// period. nil leaves a field; "" clears it (document type and law go back
// to their defaults).
type ServiceEntryInput struct {
	DocumentType     *string          `json:"document_type"`
	MissingDayReason *string          `json:"missing_day_reason"`
	OccupationCode   *string          `json:"occupation_code"`
	IncentiveLaw     *string          `json:"incentive_law"`
	ExitCode         *string          `json:"exit_code"`
	Bonus            *decimal.Decimal `json:"bonus"`
}

// applyServiceEntry validates in on top of cur.
func applyServiceEntry(cur ServiceEntry, in ServiceEntryInput) (ServiceEntry, error) {
	e := cur
	trim := func(p *string) (string, bool) {
		if p == nil {
			return "", false
		}
		return strings.TrimSpace(*p), true
	}
	if v, ok := trim(in.DocumentType); ok {
		if v == "" {
			v = DefaultDocumentType
		}
		if !inCatalog(DocumentTypes, v) {
			return e, fmt.Errorf("%w: document_type is not in the SGK catalog", ErrInvalid)
		}
		e.DocumentType = v
	}
	if v, ok := trim(in.MissingDayReason); ok {
		if v != "" && !inCatalog(MissingDayReasons, v) {
			return e, fmt.Errorf("%w: missing_day_reason is not in the SGK catalog", ErrInvalid)
		}
		e.MissingDayReason = v
	}
	if v, ok := trim(in.OccupationCode); ok {
		if v != "" && !occupationCodeRe.MatchString(v) {
			return e, fmt.Errorf("%w: occupation_code must look like 2411.01", ErrInvalid)
		}
		e.OccupationCode = v
	}
	if v, ok := trim(in.IncentiveLaw); ok {
		if v == "" {
			v = DefaultIncentiveLaw
		}
		if !incentiveLawRe.MatchString(v) {
			return e, fmt.Errorf("%w: incentive_law must be five digits", ErrInvalid)
		}
		e.IncentiveLaw = v
	}
	if v, ok := trim(in.ExitCode); ok {
		if v != "" && !exitCodeRe.MatchString(v) {
			return e, fmt.Errorf("%w: exit_code must be two digits", ErrInvalid)
		}
		e.ExitCode = v
	}
	if in.Bonus != nil {
		if in.Bonus.IsNegative() || in.Bonus.GreaterThan(decimal.NewFromInt(1_000_000_000)) {
			return e, fmt.Errorf("%w: bonus must be between 0 and 1000000000", ErrInvalid)
		}
		e.Bonus = in.Bonus.Round(2)
	}
	if e.DocumentType == "" {
		e.DocumentType = DefaultDocumentType
	}
	if e.IncentiveLaw == "" {
		e.IncentiveLaw = DefaultIncentiveLaw
	}
	return e, nil
}

// UpdateServiceEntry saves the declaration fields of an employee who is in
// the period's payroll and returns the employee's service line.
func (s *Service) UpdateServiceEntry(ctx context.Context, taxpayerID, actorID int64, period string, employee uuid.UUID, in ServiceEntryInput) (ServiceLine, error) {
	if !periodRe.MatchString(period) {
		return ServiceLine{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	emp, err := s.q.GetEmployeeByUUID(ctx, db.GetEmployeeByUUIDParams{TaxpayerID: taxpayerID, Uuid: employee})
	if errors.Is(err, pgx.ErrNoRows) {
		return ServiceLine{}, ErrNotFound
	}
	if err != nil {
		return ServiceLine{}, err
	}
	present, err := s.q.PayrollLineOfEmployee(ctx, db.PayrollLineOfEmployeeParams{
		TaxpayerID: taxpayerID, Period: period, EmployeeID: pgtype.Int8{Int64: emp.ID, Valid: true},
	})
	if err != nil {
		return ServiceLine{}, err
	}
	if !present {
		return ServiceLine{}, ErrNotFound
	}
	cur := ServiceEntry{DocumentType: DefaultDocumentType, IncentiveLaw: DefaultIncentiveLaw, Bonus: decimal.Zero}
	row, err := s.q.GetSgkServiceEntry(ctx, db.GetSgkServiceEntryParams{TaxpayerID: taxpayerID, Period: period, EmployeeID: emp.ID})
	switch {
	case err == nil:
		cur = ServiceEntry{
			DocumentType: strings.TrimSpace(row.DocumentType), MissingDayReason: strings.TrimSpace(row.MissingDayReason.String),
			OccupationCode: row.OccupationCode.String, IncentiveLaw: strings.TrimSpace(row.IncentiveLaw),
			ExitCode: strings.TrimSpace(row.ExitCode.String), Bonus: dec(row.Bonus),
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return ServiceLine{}, err
	}
	next, err := applyServiceEntry(cur, in)
	if err != nil {
		return ServiceLine{}, err
	}
	if _, err := s.q.UpsertSgkServiceEntry(ctx, db.UpsertSgkServiceEntryParams{
		TaxpayerID: taxpayerID, Period: period, EmployeeID: emp.ID, DocumentType: next.DocumentType,
		MissingDayReason: optText(next.MissingDayReason), OccupationCode: optText(next.OccupationCode),
		IncentiveLaw: next.IncentiveLaw, ExitCode: optText(next.ExitCode), Bonus: num(next.Bonus), UpdatedBy: actor(actorID),
	}); err != nil {
		return ServiceLine{}, err
	}
	list, err := s.ServiceList(ctx, taxpayerID, period)
	if err != nil {
		return ServiceLine{}, err
	}
	for _, l := range list.Lines {
		if l.EmployeeUUID != nil && *l.EmployeeUUID == employee {
			return l, nil
		}
	}
	return ServiceLine{}, ErrNotFound
}

// ---- file ----

// Export formats of the service list.
const (
	ServiceFormatXLSX = "xlsx"
	ServiceFormatCSV  = "csv"
)

// ServiceFile is a produced service list file.
type ServiceFile struct {
	Data        []byte
	Name        string
	ContentType string
}

// ServiceIncompleteError lists the blocking findings (row and code only,
// never a national id).
type ServiceIncompleteError struct {
	Findings []ServiceFinding
}

// ServiceFinding is one blocking finding.
type ServiceFinding struct {
	Row  int
	Code string
}

func (e *ServiceIncompleteError) Error() string {
	return fmt.Sprintf("%s (%d)", ErrServiceIncomplete.Error(), len(e.Findings))
}

func (e *ServiceIncompleteError) Unwrap() error { return ErrServiceIncomplete }

// splitName: e-Bildirge asks for ad and soyad apart; the last word is the
// soyad.
func splitName(full string) (string, string) {
	f := strings.Fields(full)
	if len(f) < 2 {
		return strings.Join(f, " "), ""
	}
	return strings.Join(f[:len(f)-1], " "), f[len(f)-1]
}

var serviceHeaders = []string{
	"Sıra", "TC Kimlik No", "Ad", "Soyad", "Belge Türü", "Kanun No", "Prim Günü", "Hak Edilen Ücret",
	"Prim İkramiye", "PEK Toplam", "Eksik Gün Sayısı", "Eksik Gün Nedeni", "Giriş Günü", "Çıkış Günü",
	"Çıkış Kodu", "Meslek Kodu",
}

func optInt(p *int32) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(int(*p))
}

func optStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// trMoney writes an amount the way Turkish Excel reads it (1234,56).
func trMoney(d decimal.Decimal) string { return strings.Replace(d.StringFixed(2), ".", ",", 1) }

// ExportServiceList builds the service list file with the full national
// ids. Blocking findings refuse the file (ServiceIncompleteError).
func (s *Service) ExportServiceList(ctx context.Context, taxpayerID int64, period, format string) (ServiceFile, error) {
	if format == "" {
		format = ServiceFormatXLSX
	}
	if format != ServiceFormatXLSX && format != ServiceFormatCSV {
		return ServiceFile{}, fmt.Errorf("%w: format must be xlsx or csv", ErrInvalid)
	}
	rows, has, err := s.serviceRows(ctx, taxpayerID, period)
	if err != nil {
		return ServiceFile{}, err
	}
	if !has || len(rows) == 0 {
		return ServiceFile{}, ErrNotFound
	}
	srcs := make([]serviceSource, len(rows))
	for i, r := range rows {
		srcs[i] = sourceOf(r)
	}
	list, err := BuildServiceList(period, has, srcs)
	if err != nil {
		return ServiceFile{}, err
	}
	if !list.Ready {
		ie := &ServiceIncompleteError{}
		for _, l := range list.Lines {
			for _, is := range l.Issues {
				if is.Severity == SeverityError {
					ie.Findings = append(ie.Findings, ServiceFinding{Row: l.Row, Code: is.Code})
				}
			}
		}
		return ServiceFile{}, ie
	}
	table := make([][]string, 0, len(rows))
	for i, r := range rows {
		l := list.Lines[i]
		tckn, err := s.openNationalID(taxpayerID, r.NationalIDSealed, r.NationalIDDigest.String)
		if err != nil {
			return ServiceFile{}, &ServiceIncompleteError{Findings: []ServiceFinding{{Row: l.Row, Code: IssueSGKNationalIDMissing}}}
		}
		name := l.FullName
		if r.FullName.Valid {
			name = r.FullName.String
		}
		first, last := splitName(name)
		table = append(table, []string{
			strconv.Itoa(l.Row), tckn, first, last, l.DocumentType, l.IncentiveLaw, strconv.Itoa(int(l.PremiumDays)),
			trMoney(l.Earnings), trMoney(l.Bonus), trMoney(l.PEK), strconv.Itoa(int(l.MissingDays)), optStr(l.MissingDayReason),
			optInt(l.HireDay), optInt(l.ExitDay), optStr(l.ExitCode), optStr(l.OccupationCode),
		})
	}
	base := "sgk-hizmet-listesi-" + period
	if format == ServiceFormatCSV {
		data, err := serviceCSV(table)
		return ServiceFile{Data: data, Name: base + ".csv", ContentType: "text/csv; charset=utf-8"}, err
	}
	data, err := serviceXLSX(period, table)
	return ServiceFile{Data: data, Name: base + ".xlsx", ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"}, err
}

// serviceCSV: UTF-8 with BOM, ";" separated (Turkish Excel).
func serviceCSV(table [][]string) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	if err := w.Write(serviceHeaders); err != nil {
		return nil, err
	}
	if err := w.WriteAll(table); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// serviceXLSX writes every cell as text so the TCKN and codes keep their
// leading zeros.
func serviceXLSX(period string, table [][]string) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := "Hizmet " + period
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	for j, h := range serviceHeaders {
		cell, _ := excelize.CoordinatesToCellName(j+1, 1)
		_ = f.SetCellStr(sheet, cell, h)
		_ = f.SetCellStyle(sheet, cell, cell, head)
	}
	for i, row := range table {
		for j, v := range row {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+2)
			_ = f.SetCellStr(sheet, cell, v)
		}
	}
	_ = f.SetColWidth(sheet, "B", "D", 16)
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
