package helper

// Görev API'si (luca-ajan-sozlesme.md sürüm 1.6): masaüstü görevleri yoklar,
// üstlenir, ilerlemeyi ve her dosyanın sonucunu hemen, en sonda görevin
// sonucunu bildirir. OpenAPI'de yol değişkenleri {agentTaskUuid} ve
// {agentFileUuid} adıyla yazılır; URL biçimi aynıdır
// (/v1/tenant/agent-tasks/{agentTaskUuid}/files/{agentFileUuid}/…).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Görev türleri.
const (
	KindPartySync  = "luca_cari_sync"
	KindBulkExport = "luca_bulk_export"
	// Luca'dan rapor indirme (sözleşme 1.6): yardımcı raporu Excel olarak
	// indirip report-file ucuna yükler; HAKAN içe aktarır.
	KindTrialBalanceExport = "luca_trial_balance_export"
	KindPayrollExport      = "luca_payroll_export"
	// KindChartRead Luca'dan kurulum: mükellefin Luca hesap planı okunur
	// (salt okuma; plan.go ReadPlan) ve görev sonucuyla gönderilir.
	KindChartRead = "luca_chart_read"
)

// isReport Luca'dan rapor indirme görevi mi.
func isReport(kind string) bool {
	return kind == KindTrialBalanceExport || kind == KindPayrollExport
}

// Görev durumları.
const (
	StatusQueued      = "queued"
	StatusClaimed     = "claimed"
	StatusWaitingUser = "waiting_user"
	StatusRunning     = "running"
)

// Görev sonuçları (POST …/result outcome).
const (
	OutcomeDone       = "done"
	OutcomeFailed     = "failed"
	OutcomeNeedsCheck = "needs_check"
)

// Ajanın hata kodları (sözleşme §3).
const (
	CodeLoginTimeout = "LOGIN_TIMEOUT"
	CodeFirmMismatch = "FIRM_MISMATCH"
	CodeFirmNotFound = "FIRM_NOT_FOUND"
	CodeScreen       = "SCREEN_CHANGED"
	CodeDomain       = "DOMAIN_BLOCKED"
	CodeRate         = "RATE_LIMITED"
	CodeBrowser      = "BROWSER_CLOSED"
	CodeUnread       = "UPLOAD_RESULT_UNREAD"
	CodeCancelled    = "USER_CANCELLED"
	CodeDownload     = "DOWNLOAD_TIMEOUT"
)

// Taxpayer görevdeki mükellef (firma doğrulaması için). LucaLabel ofisin
// onayladığı Luca firma adı (şema 3; boş: henüz eşleştirilmedi): yalnız
// listede adayı bulmak içindir, VKN/TCKN her seferinde başlıktan doğrulanır.
type Taxpayer struct {
	Title     string `json:"title"`
	TaxID     string `json:"tax_id"`
	LucaLabel string `json:"luca_label,omitempty"`
}

// TaskAgent görevi üstlenen ajan.
type TaskAgent struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// TaskProgress ilerleme.
type TaskProgress struct {
	Step    int    `json:"step"`
	Steps   int    `json:"steps"`
	Message string `json:"message"`
}

// TaskDocument dosyadaki bir belge.
type TaskDocument struct {
	DocumentKey  string `json:"document_key"`
	DocumentNo   string `json:"document_no"`
	DocumentDate string `json:"document_date"`
}

// TaskFile görevin bir dosyası (AgentTaskFile).
type TaskFile struct {
	UUID        string            `json:"uuid"`
	Sequence    int               `json:"sequence"`
	Kind        string            `json:"kind"`
	Name        string            `json:"name"`
	ContentType string            `json:"content_type"`
	Size        int64             `json:"size"`
	SHA256      string            `json:"sha256"`
	Entries     int               `json:"entries"`
	Luca        map[string]string `json:"luca,omitempty"`
	Documents   []TaskDocument    `json:"documents,omitempty"`
	Status      string            `json:"status"`
}

// TaskCounterparty görevin bir carisi (AgentTaskCounterparty).
type TaskCounterparty struct {
	TaxID            string `json:"tax_id"`
	Title            string `json:"title"`
	MainCode         string `json:"main_code"`
	Status           string `json:"status"`
	AccountCode      string `json:"account_code,omitempty"`
	HakanAccountCode string `json:"hakan_account_code,omitempty"`
}

// Task sunucudaki görev (AgentTask).
type Task struct {
	UUID           string   `json:"uuid"`
	RunUUID        *string  `json:"run_uuid"`
	Sequence       int      `json:"sequence"`
	Kind           string   `json:"kind"`
	EngagementUUID string   `json:"engagement_uuid"`
	Taxpayer       Taxpayer `json:"taxpayer"`
	Period         *string  `json:"period"`
	// PeriodStart mizan görevinde başlangıç ayı (YYYY-MM); diğerlerinde boş.
	PeriodStart *string `json:"period_start"`
	// ResultUUID rapor görevinde HAKAN'a aktarılan belge.
	ResultUUID     *string            `json:"result_uuid"`
	Status         string             `json:"status"`
	Approved       bool               `json:"approved"`
	Agent          *TaskAgent         `json:"agent"`
	Progress       *TaskProgress      `json:"progress"`
	Files          []TaskFile         `json:"files"`
	Counterparties []TaskCounterparty `json:"counterparties"`
	ErrorCode      string             `json:"error_code,omitempty"`
	// DisplayReason sunucunun satır için yazdığı açık neden (panelle aynı).
	DisplayReason string `json:"display_reason,omitempty"`
	// AccountStepPending: dosyalar, yardımcı Luca hesap planını gönderip
	// cari adımını bildirene kadar kurulmaz (plan.go). Accounts: sunucunun
	// Luca'da açılmasını istediği hesaplar ve sonuçları.
	AccountStepPending bool          `json:"account_step_pending,omitempty"`
	Accounts           []TaskAccount `json:"accounts,omitempty"`
}

// Hesap açma durumları (TaskAccount.Status, AccountResult.Status).
const (
	AccountPending = "pending"
	AccountOpened  = "opened"
	AccountFailed  = "failed"
)

// TaskAccount görevin Luca'da açtırdığı hesap (AgentTaskAccount).
type TaskAccount struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	For    string `json:"for,omitempty"`
	Status string `json:"status"`
}

// AccountResult açılması istenen bir hesabın sonucu (opened | failed).
type AccountResult struct {
	Code    string `json:"code"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

func (t Task) run() string {
	if t.RunUUID == nil {
		return ""
	}
	return *t.RunUUID
}

// EntryResult hatalı satır raporunun bir satırı.
type EntryResult struct {
	EntryNo     string `json:"entry_no,omitempty"`
	DocumentNo  string `json:"document_no,omitempty"`
	Row         int    `json:"row,omitempty"`
	Status      string `json:"status"`
	LucaEntryNo string `json:"luca_entry_no,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// FileResult POST …/files/{f}/result gövdesi.
type FileResult struct {
	AgentUUID   string        `json:"agent_uuid"`
	Status      string        `json:"status"` // ok | failed | unknown
	LucaMessage string        `json:"luca_message,omitempty"`
	Entries     []EntryResult `json:"entries"`
	// ImportedCount Luca'nın kısmen aldığı dosyada aldığı satır sayısı
	// (status failed). Sunucu bu dosyayı "Tekrar dene"de yeniden göndermez.
	ImportedCount *int `json:"imported_count,omitempty"`
}

// CounterpartyResult görev sonucundaki cari.
type CounterpartyResult struct {
	TaxID       string `json:"tax_id"`
	MainCode    string `json:"main_code"`
	Status      string `json:"status"` // found | created | failed
	AccountCode string `json:"account_code,omitempty"`
	Title       string `json:"title,omitempty"`
	Message     string `json:"message,omitempty"`
}

// TaskResult POST …/result gövdesi.
type TaskResult struct {
	AgentUUID      string               `json:"agent_uuid"`
	Outcome        string               `json:"outcome"`
	ErrorCode      string               `json:"error_code,omitempty"`
	ErrorMessage   string               `json:"error_message,omitempty"`
	Counterparties []CounterpartyResult `json:"counterparties,omitempty"`
	// Ledger e-Defter uyumu kontrolünün okuması (yalnızca done sonucunda).
	Ledger *LedgerResult `json:"edefter,omitempty"`
	// Plan hesap planı okumasının sonucu (luca_chart_read, yalnız done).
	Plan *PlanRead `json:"plan,omitempty"`
	// LucaLabel yardımcı firmayı ünvan eşleşmesiyle seçti ve başlıktaki
	// VKN/TCKN tuttu: Luca'daki adı. Sunucu mükellefin luca_label'ı olarak
	// saklar; sonraki görevde doğrudan kullanılır.
	LucaLabel string `json:"luca_label,omitempty"`
}

// ProgressReport POST …/progress gövdesi.
type ProgressReport struct {
	AgentUUID string `json:"agent_uuid"`
	Status    string `json:"status"` // waiting_user | running
	Step      int    `json:"step,omitempty"`
	Steps     int    `json:"steps,omitempty"`
	Message   string `json:"message,omitempty"`
}

// Transport HAKAN API'sine istek (agent.Client karşılar).
type Transport interface {
	DoJSON(ctx context.Context, method, path string, in, out any) error
	Download(ctx context.Context, path string) ([]byte, error)
}

// FileUploader çok parçalı dosya yükleme (agent.Client karşılar). Rapor
// görevlerinde indirilen Excel bununla gönderilir.
type FileUploader interface {
	UploadFile(ctx context.Context, path string, fields map[string]string, fileName string, data []byte, out any) error
}

// HTTPStatuser API hatasının HTTP durumunu ve kodunu verir.
type HTTPStatuser interface {
	HTTPStatus() int
	ErrorCode() string
}

func apiStatus(err error) (int, string) {
	var s HTTPStatuser
	if errors.As(err, &s) {
		return s.HTTPStatus(), s.ErrorCode()
	}
	return 0, ""
}

// TaskClient görev uçları.
type TaskClient struct{ T Transport }

const tasksPath = "/v1/tenant/agent-tasks"

// taskPath /v1/tenant/agent-tasks/{agentTaskUuid}.
func taskPath(agentTaskUUID string) string { return tasksPath + "/" + url.PathEscape(agentTaskUUID) }

// Open açık görevler (yoklama). agentUUID verilirse sunucu bu bilgisayarın
// son yoklama zamanını yazar (panelde "Aktarıcı bilgisayar" göstergesi).
func (c TaskClient) Open(ctx context.Context, agentUUID string) ([]Task, error) {
	var page struct {
		Items []Task `json:"items"`
	}
	err := c.T.DoJSON(ctx, http.MethodGet, openQuery(agentUUID), nil, &page)
	return page.Items, err
}

// Claim görevi üstlenir (aynı ajan için idempotent).
func (c TaskClient) Claim(ctx context.Context, taskUUID, agentUUID string) (Task, error) {
	return c.ClaimWith(ctx, taskUUID, agentUUID, false)
}

// ClaimWith görevi üstlenir. planStep: yardımcı Luca hesap planını okuyup
// eksik hesapları açabiliyor (haritada ekran var); sunucu bütün dosyaları
// cari adımının sonucuna bırakır. Bildirmeyen yardımcı için hiçbir şey
// değişmez.
func (c TaskClient) ClaimWith(ctx context.Context, taskUUID, agentUUID string, planStep bool) (Task, error) {
	var t Task
	// cari_step: bu sürüm toplu aktarımın cari adımını kendisi çalıştırır;
	// sunucu fatura dosyalarını adımın sonucuna (PartyStep) bırakır.
	body := map[string]any{"agent_uuid": agentUUID, "cari_step": true}
	if planStep {
		body["plan_step"] = true
	}
	err := c.T.DoJSON(ctx, http.MethodPost, taskPath(taskUUID)+"/claim", body, &t)
	return t, err
}

// PartyStepReport POST …/cari-step gövdesi: toplu aktarımın cari adımında
// Luca'da bulunan ya da açılan cariler.
type PartyStepReport struct {
	AgentUUID      string               `json:"agent_uuid"`
	Counterparties []CounterpartyResult `json:"counterparties"`
	// Plan Luca'dan okunan hesap planı (plan.go). PlanOnly: yalnız plan
	// gönderilir, sunucu açılacak hesapları görevde (Accounts) döner ve
	// dosya kurmaz. Adımı bitiren bildirimde Plan, yüklemeden sonra yeniden
	// okunan listedir; Accounts açılan hesapların sonucudur.
	Plan     *PlanRead       `json:"plan,omitempty"`
	PlanOnly bool            `json:"plan_only,omitempty"`
	Accounts []AccountResult `json:"accounts,omitempty"`
}

// PartyStep toplu aktarımın cari adımını bitirir: sunucu cari kodlarını
// yazar, bekleyen fatura dosyalarını kurar ve görevi dosyalarıyla döner.
func (c TaskClient) PartyStep(ctx context.Context, taskUUID string, rep PartyStepReport) (Task, error) {
	var t Task
	if rep.Counterparties == nil {
		rep.Counterparties = []CounterpartyResult{}
	}
	err := c.T.DoJSON(ctx, http.MethodPost, taskPath(taskUUID)+"/cari-step", rep, &t)
	return t, err
}

// Progress ilerleme bildirir.
func (c TaskClient) Progress(ctx context.Context, taskUUID string, p ProgressReport) error {
	return c.T.DoJSON(ctx, http.MethodPost, taskPath(taskUUID)+"/progress", p, nil)
}

// FileResultPath dosya sonucunun ucu
// (…/agent-tasks/{agentTaskUuid}/files/{agentFileUuid}/result).
func FileResultPath(agentTaskUUID, agentFileUUID string) string {
	return taskPath(agentTaskUUID) + "/files/" + url.PathEscape(agentFileUUID) + "/result"
}

// ResultPath görev sonucunun ucu.
func ResultPath(taskUUID string) string { return taskPath(taskUUID) + "/result" }

// Post sonuç gönderir (dosya ya da görev).
func (c TaskClient) Post(ctx context.Context, path string, body any) error {
	return c.T.DoJSON(ctx, http.MethodPost, path, body, nil)
}

// PostTask sonucu gönderir ve sunucunun döndüğü görevi okur: görevin son
// durumu sunucunun kararıdır (ör. ilk aktarımda "kontrol edin").
func (c TaskClient) PostTask(ctx context.Context, path string, body any) (Task, error) {
	var t Task
	err := c.T.DoJSON(ctx, http.MethodPost, path, body, &t)
	return t, err
}

// ErrChecksum indirilen dosya görevdeki özetle tutmadı.
var ErrChecksum = errors.New("indirilen dosya görevdeki dosyayla aynı değil (özet tutmadı)")

// DownloadFile görev dosyasını indirir ve SHA-256'yı denetler.
func (c TaskClient) DownloadFile(ctx context.Context, taskUUID string, f TaskFile) ([]byte, error) {
	data, err := c.T.Download(ctx, taskPath(taskUUID)+"/files/"+url.PathEscape(f.UUID)+"/content")
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if f.SHA256 != "" && !strings.EqualFold(hex.EncodeToString(sum[:]), f.SHA256) {
		return nil, ErrChecksum
	}
	return data, nil
}

// ErrNoUploader taşıyıcı dosya yüklemeyi desteklemiyor.
var ErrNoUploader = errors.New("bu sürüm rapor dosyası yükleyemiyor")

// LucaCompaniesPath Luca firma listesindeki adların gönderildiği uç.
const LucaCompaniesPath = "/v1/tenant/luca-companies"

// LucaCompanies POST /v1/tenant/luca-companies gövdesi: adlar ve (Luca'dan
// kurulum için) seçeneğin yazısında VKN/TCKN görünen firmalar.
type LucaCompanies struct {
	AgentUUID string        `json:"agent_uuid"`
	Names     []string      `json:"names"`
	Companies []LucaCompany `json:"companies,omitempty"`
}

// LucaCompany firma listesindeki bir ad ve seçeneğin yazısında görünen
// VKN/TCKN (yoksa boş). Sunucu sağlama hanesi tutmayanı saklamaz; firma her
// görevde yine Luca başlığından doğrulanır.
type LucaCompany struct {
	Name  string `json:"name"`
	TaxID string `json:"tax_id,omitempty"`
}

// ReportFilePath rapor dosyasının ucu (…/agent-tasks/{agentTaskUuid}/report-file).
func ReportFilePath(taskUUID string) string { return taskPath(taskUUID) + "/report-file" }

// ReportFile Luca'dan inen rapor dosyasını gönderir; sunucu içe aktarıp
// görevi kendisi bitirir (done ya da failed) ve görevi döner.
func (c TaskClient) ReportFile(ctx context.Context, taskUUID, agentUUID, fileName string, data []byte) (Task, error) {
	up, ok := c.T.(FileUploader)
	if !ok {
		return Task{}, ErrNoUploader
	}
	var t Task
	err := up.UploadFile(ctx, ReportFilePath(taskUUID), map[string]string{"agent_uuid": agentUUID}, fileName, data, &t)
	return t, err
}
