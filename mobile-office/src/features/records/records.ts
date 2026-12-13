/**
 * Ayın kayıtları (#1167, web'deki ay ekranının "Kayıtlar" görünümü):
 * ayın kaynak kayıtları türlerine göre (alış / satış faturası, masraf, Z
 * raporu, banka hareketi). Her kaydın hesap kodu, güveni, durumu (kod
 * bekliyor / öneri / onaylı / aktarıldı), uyarıları ve fişi. Veri mevcut
 * listelerden gelir (faturalar, hesap kodu önerileri, masraflar, Z
 * raporları, banka eşleştirmesi, açık uyarılar, Luca önizlemesinin fişleri);
 * burada yalnız birleştirilir. Web'deki `lib/month-records.ts`'in mobil
 * eşi. Saf modül: ağ ve React yok, node --test ile sınanır.
 */
import type { Schemas } from '../../core/api/envelope';

export type Invoice = Schemas['OfficeInvoice'];
export type Suggestion = Schemas['Suggestion'];
export type Expense = Schemas['Expense'];
export type RetailSale = Schemas['RetailSale'];
export type BankPosting = Schemas['BankPosting'];
export type DataWarning = Schemas['DataWarning'];
export type PreviewEntry = Schemas['JournalPreviewEntry'];
export type PreviewIssue = Schemas['JournalPreviewIssue'];
export type PreviewLine = Schemas['JournalPreviewLine'];

export type RecordKind = PreviewEntry['kind'];
export type RecordSource = 'invoice' | 'expense' | 'retail_sale' | 'bank_transaction';
export type RecordStatus = 'needs_code' | 'suggested' | 'approved' | 'transferred';
export type CodeOrigin = 'assigned' | 'suggested' | 'setting' | 'none';
export type Severity = 'info' | 'warning' | 'blocker';

/** Ekranın tür sekmeleri, sırasıyla ("other": elle fiş ve bordro listelenmez). */
export const RECORD_KINDS: readonly Exclude<RecordKind, 'other'>[] = ['purchase_invoice', 'sales_invoice', 'expense', 'z_report', 'bank'];

export const kindLabel: Record<RecordKind, string> = {
  purchase_invoice: 'Alış faturası',
  sales_invoice: 'Satış faturası',
  expense: 'Masraf',
  z_report: 'Z raporu',
  bank: 'Banka',
  other: 'Diğer',
};

/** Sekmenin kısa adı (dar ekran). */
export const kindTab: Record<RecordKind, string> = {
  purchase_invoice: 'Alış',
  sales_invoice: 'Satış',
  expense: 'Masraf',
  z_report: 'Z raporu',
  bank: 'Banka',
  other: 'Diğer',
};

export const statusLabel: Record<RecordStatus, string> = {
  needs_code: 'Kod bekliyor',
  suggested: 'Öneri',
  approved: 'Onaylı',
  transferred: 'Aktarıldı',
};

export const statusTone: Record<RecordStatus, 'warning' | 'brand' | 'success' | 'neutral'> = {
  needs_code: 'warning',
  suggested: 'brand',
  approved: 'success',
  transferred: 'neutral',
};

export type RecordWarning = { key: string; code: string; severity: Severity; params: Record<string, unknown>; warning: string | null; issue: PreviewIssue | null };

export type RecordDraft = { uuid: string; status: PreviewEntry['status']; entryNo: number };

export type MonthRecord = {
  /** `${source}:${uuid}`: ekranda tekil. */
  key: string;
  kind: RecordKind;
  source: RecordSource;
  uuid: string;
  date: string | null;
  number: string;
  party: string;
  description: string;
  amount: string | null;
  currency: string;
  direction?: 'in' | 'out';
  code: string;
  codeName: string;
  codeCount: number;
  codeOrigin: CodeOrigin;
  /** Önerinin güveni (0–1); öneri yoksa null. */
  confidence: number | null;
  reason: string;
  reasonCode: string;
  /** Onay bekleyen hesap kodu önerileri (fatura). */
  pending: Suggestion[];
  /** Kaydın canlı hesap kodu önerileri (fatura; kod değiştirme). */
  suggestions: Suggestion[];
  status: RecordStatus;
  warnings: RecordWarning[];
  /** "İncelemeye işaretle" uyarısının uuid'i (açıksa). */
  flag: string | null;
  draft: RecordDraft | null;
  /** Fişin fotoğrafı: yüklemenin uuid'i (Z raporu). */
  receipt: string | null;
  /** Masrafın belgesi var (fotoğraf ya da PDF). */
  hasFile: boolean;
  /** Masraf / Z raporu onaylı (fişi taslakta kalmış olabilir). */
  sourceApproved: boolean;
  /** Kaydın oluşturulduğu an (masraf, Z raporu): "Yeni" işareti. */
  createdAt: string | null;
  /** Mükellefin telefondan gönderdiği fiş (masraf, Z raporu). */
  fromTaxpayer: boolean;
};

export const FLAG_CODE = 'REVIEW_FLAGGED';

/** Düşük güven: inceleme kuyruğunun "düşük" kademesi (%60 altı). */
export function lowConfidence(r: Pick<MonthRecord, 'confidence' | 'status'>): boolean {
  return r.status === 'suggested' && r.confidence !== null && r.confidence < 0.6;
}

export function blocking(r: Pick<MonthRecord, 'warnings'>): boolean {
  return r.warnings.some((w) => w.severity === 'blocker');
}

/** Dikkat isteyen kayıt: kodu yok, uyarılı, işaretli ya da güveni düşük. */
export function needsAttention(r: MonthRecord): boolean {
  return r.status === 'needs_code' || r.warnings.length > 0 || !!r.flag || lowConfidence(r);
}

/** Son 24 saatte gelen ve henüz karar verilmemiş mükellef fişi: "Yeni". */
export function isNew(r: Pick<MonthRecord, 'createdAt' | 'status' | 'sourceApproved'>, now = Date.now()): boolean {
  if (!r.createdAt || r.sourceApproved || r.status === 'approved' || r.status === 'transferred') return false;
  const t = Date.parse(r.createdAt);
  return Number.isFinite(t) && now - t < 24 * 60 * 60 * 1000;
}

/** Güven yüzdesi: 0.874 → "%87". */
export function confidenceLabel(c: number | null): string {
  return c === null ? '' : `%${Math.round(c * 100)}`;
}

export type MonthSources = {
  invoices?: readonly Invoice[];
  suggestions?: readonly Suggestion[];
  expenses?: readonly Expense[];
  retailSales?: readonly RetailSale[];
  bank?: readonly BankPosting[];
  warnings?: readonly DataWarning[];
  entries?: readonly PreviewEntry[];
};

const LIVE = new Set(['pending', 'auto_accepted', 'accepted', 'corrected']);

const keyOf = (source: RecordSource, uuid: string) => `${source}:${uuid}`;

function str(v: unknown): string {
  return typeof v === 'string' ? v : '';
}

export function codeOf(value: unknown): string {
  return value && typeof value === 'object' ? str((value as Record<string, unknown>).account_code) : '';
}

function nameOf(value: unknown): string {
  return value && typeof value === 'object' ? str((value as Record<string, unknown>).account_name) : '';
}

function confidenceOf(s: Pick<Suggestion, 'confidence'>): number {
  const n = Number(s.confidence);
  return Number.isFinite(n) ? n : 0;
}

const isLineCode = (s: Suggestion) => s.target_type === 'invoice_item' && s.target_field === 'account_code';

/** Kod değişiminde düzeltilecek fatura önerileri: satır hesapları. */
export function lineSuggestions(r: Pick<MonthRecord, 'suggestions'>): Suggestion[] {
  return r.suggestions.filter(isLineCode);
}

export function liveLineCode(s: Suggestion): boolean {
  return isLineCode(s) && LIVE.has(s.status);
}

function invoiceCode(list: readonly Suggestion[]) {
  const lines = list.filter(isLineCode);
  const use = lines.length ? lines : list;
  const codes: string[] = [];
  let name = '';
  for (const s of use) {
    const c = codeOf(s.applied_value) || codeOf(s.proposed_value);
    if (c && !codes.includes(c)) codes.push(c);
    if (!name && c && c === codes[0]) name = nameOf(s.applied_value) || nameOf(s.proposed_value);
  }
  const pending = use.filter((s) => s.status === 'pending');
  const rated = pending.length ? pending : use;
  let confidence: number | null = null;
  let reason = '';
  for (const s of rated) {
    const c = confidenceOf(s);
    if (confidence === null || c < confidence) {
      confidence = c;
      reason = s.rationale ?? '';
    }
  }
  return { code: codes[0] ?? '', codes: codes.length, name, confidence, reason };
}

function draftOf(e: PreviewEntry | undefined): RecordDraft | null {
  return e ? { uuid: e.uuid, status: e.status, entryNo: e.entry_no } : null;
}

function mainLine(e: PreviewEntry | undefined): PreviewLine | null {
  if (!e) return null;
  return e.lines.find((l) => l.role !== 'vat' && l.role !== 'cari') ?? e.lines[0] ?? null;
}

function draftStatus(draft: RecordDraft | null, fallback: RecordStatus): RecordStatus {
  if (draft?.status === 'exported') return 'transferred';
  if (draft?.status === 'approved') return 'approved';
  return fallback;
}

/** Fişin sorununun önemi: aktarımı durduran kırmızı. */
function issueSeverity(is: PreviewIssue): Severity {
  if (is.blocking) return 'blocker';
  switch (is.code) {
    case 'unknown_account':
    case 'parent_account':
    case 'possible_duplicate':
    case 'already_exported':
    case 'vat_mismatch':
    case 'cari_conflict':
      return 'warning';
    case 'cari_missing':
      return is.detail === 'needs_code' ? 'warning' : 'info';
    default:
      return 'info';
  }
}

/** Dönem uyarısının (banka kontrolü) adını verdiği hareketler. */
function periodTransactions(params: Record<string, unknown>): string[] {
  const out: string[] = [];
  const groups = Array.isArray(params.groups) ? params.groups : [];
  for (const g of groups) {
    const txs = g && typeof g === 'object' ? (g as Record<string, unknown>).transactions : null;
    if (!Array.isArray(txs)) continue;
    for (const t of txs) {
      const u = t && typeof t === 'object' ? str((t as Record<string, unknown>).uuid) : '';
      if (u) out.push(u);
    }
  }
  return out;
}

type Partial = Omit<MonthRecord, 'warnings' | 'flag' | 'key'> & { checks?: readonly string[] };

/**
 * Ayın kayıtları: kaynak listelerden, fişleri ve uyarıları kayda bağlanmış;
 * tarihe göre sıralı. Kaynağı listede olmayan fiş (elle fiş, bordro) bu
 * ekranda gösterilmez (web'de "Diğer").
 */
export function buildMonthRecords(src: MonthSources): MonthRecord[] {
  const draftBy = new Map<string, PreviewEntry>();
  for (const e of src.entries ?? [])
    for (const s of e.sources ?? []) {
      const k = keyOf(s.kind, s.uuid);
      const prev = draftBy.get(k);
      if (!prev || prev.status === 'exported') draftBy.set(k, e);
    }
  const entryByUuid = new Map((src.entries ?? []).map((e) => [e.uuid, e]));

  const warnBy = new Map<string, DataWarning[]>();
  const addWarn = (k: string, w: DataWarning) => {
    const list = warnBy.get(k) ?? [];
    if (!list.some((x) => x.uuid === w.uuid)) list.push(w);
    warnBy.set(k, list);
  };
  for (const w of src.warnings ?? []) {
    if (w.status !== 'open') continue;
    if (w.entity_type === 'period') {
      for (const tx of periodTransactions(w.params ?? {})) addWarn(keyOf('bank_transaction', tx), w);
      continue;
    }
    if (!w.entity_uuid) continue;
    const source: RecordSource | null =
      w.entity_type === 'invoice' || w.entity_type === 'invoice_item'
        ? 'invoice'
        : w.entity_type === 'expense' || w.entity_type === 'retail_sale' || w.entity_type === 'bank_transaction'
          ? w.entity_type
          : null;
    if (source) addWarn(keyOf(source, w.entity_uuid), w);
  }

  const sugBy = new Map<string, Suggestion[]>();
  for (const s of src.suggestions ?? []) {
    if (!LIVE.has(s.status)) continue;
    const inv = str(s.provenance?.inputs?.invoice_uuid);
    if (!inv) continue;
    const list = sugBy.get(inv) ?? [];
    list.push(s);
    sugBy.set(inv, list);
  }

  const rank: Record<Severity, number> = { blocker: 0, warning: 1, info: 2 };
  const finish = (r: Partial): MonthRecord => {
    const key = keyOf(r.source, r.uuid);
    const warnings: RecordWarning[] = [];
    let flag: string | null = null;
    const codes = new Set<string>();
    for (const w of warnBy.get(key) ?? []) {
      if (w.code === FLAG_CODE) {
        flag = w.uuid;
        continue;
      }
      codes.add(w.code);
      warnings.push({ key: `w:${w.uuid}`, code: w.code, severity: w.severity as Severity, params: w.params ?? {}, warning: w.uuid, issue: null });
    }
    for (const c of r.checks ?? []) {
      if (codes.has(c) || c === FLAG_CODE) continue;
      codes.add(c);
      warnings.push({ key: `c:${c}`, code: c, severity: 'warning', params: {}, warning: null, issue: null });
    }
    const entry = r.draft ? entryByUuid.get(r.draft.uuid) : undefined;
    if (entry && entry.status !== 'exported')
      entry.issues.forEach((is, i) =>
        warnings.push({ key: `i:${entry.uuid}:${is.code}:${is.line_no ?? 0}:${i}`, code: is.code, severity: issueSeverity(is), params: {}, warning: null, issue: is }),
      );
    warnings.sort((a, b) => rank[a.severity] - rank[b.severity]);
    const { checks: _checks, ...rest } = r;
    return { ...rest, key, warnings, flag };
  };

  const out: MonthRecord[] = [];

  for (const inv of src.invoices ?? []) {
    if (inv.status === 'cancelled') continue;
    const entry = draftBy.get(keyOf('invoice', inv.uuid));
    const draft = draftOf(entry);
    const list = sugBy.get(inv.uuid) ?? [];
    const pending = list.filter((s) => s.status === 'pending');
    const c = invoiceCode(list);
    let code = c.code;
    let name = c.name;
    let origin: CodeOrigin = code ? (pending.length ? 'suggested' : 'assigned') : 'none';
    if (!code) {
      const l = mainLine(entry);
      if (l?.account) {
        code = l.account;
        name = l.account_name ?? '';
        origin = draft?.status === 'draft' ? 'suggested' : 'assigned';
      }
    }
    out.push(
      finish({
        kind: inv.direction === 'outgoing' ? 'sales_invoice' : 'purchase_invoice',
        source: 'invoice',
        uuid: inv.uuid,
        date: inv.issue_date ?? null,
        number: inv.invoice_number ?? '',
        party: inv.counterparty_name ?? '',
        description: '',
        amount: inv.payable_amount ?? null,
        currency: inv.currency || 'TRY',
        code,
        codeName: name,
        codeCount: Math.max(c.codes, code ? 1 : 0),
        codeOrigin: origin,
        confidence: pending.length || origin === 'suggested' ? c.confidence : null,
        reason: c.reason,
        reasonCode: '',
        pending,
        suggestions: list,
        status: draftStatus(draft, code ? 'suggested' : 'needs_code'),
        draft,
        receipt: null,
        hasFile: false,
        sourceApproved: false,
        createdAt: null,
        fromTaxpayer: false,
      }),
    );
  }

  for (const e of src.expenses ?? []) {
    if (e.approval_status === 'rejected') continue;
    const entry = draftBy.get(keyOf('expense', e.uuid));
    const draft = draftOf(entry) ?? (e.journal ? { uuid: e.journal.uuid, status: e.journal.status as RecordDraft['status'], entryNo: e.journal.entry_no } : null);
    const code = e.account_code ?? '';
    const exported = !!e.exported_at || draft?.status === 'exported';
    const status: RecordStatus = exported
      ? 'transferred'
      : e.approval_status === 'approved'
        ? draft?.status === 'draft'
          ? 'suggested'
          : 'approved'
        : code
          ? 'suggested'
          : 'needs_code';
    out.push(
      finish({
        kind: 'expense',
        source: 'expense',
        uuid: e.uuid,
        date: e.expense_date ?? null,
        number: e.receipt_number ?? '',
        party: e.vendor_name ?? '',
        description: e.category_name ?? e.description ?? '',
        amount: e.amount ?? null,
        currency: e.currency || 'TRY',
        code,
        codeName: '',
        codeCount: code ? 1 : 0,
        codeOrigin: !code ? 'none' : e.suggested ? 'suggested' : 'assigned',
        confidence: e.suggested && e.account_confidence != null ? Number(e.account_confidence) : null,
        reason: '',
        reasonCode: e.account_source ?? '',
        pending: [],
        suggestions: [],
        status,
        draft,
        receipt: null,
        hasFile: e.has_attachment,
        sourceApproved: e.approval_status === 'approved',
        createdAt: e.created_at ?? null,
        fromTaxpayer: isTaxpayerCapture(e.source_system),
        checks: [...(e.checks ?? []), ...(e.read_checks ?? [])],
      }),
    );
  }

  for (const z of src.retailSales ?? []) {
    if (z.approval_status === 'rejected') continue;
    const entry = draftBy.get(keyOf('retail_sale', z.uuid));
    const draft = draftOf(entry) ?? (z.journal ? { uuid: z.journal.uuid, status: z.journal.status as RecordDraft['status'], entryNo: z.journal.entry_no } : null);
    const l = entry?.lines.find((x) => x.credit && x.credit !== '0' && x.role !== 'vat');
    const status: RecordStatus =
      draft?.status === 'exported' ? 'transferred' : z.approval_status === 'approved' && draft?.status !== 'draft' ? 'approved' : 'suggested';
    out.push(
      finish({
        kind: 'z_report',
        source: 'retail_sale',
        uuid: z.uuid,
        date: z.sale_date ?? null,
        number: z.z_report_number ?? '',
        party: z.okc_serial_number ?? '',
        description: '',
        amount: z.total_amount ?? null,
        currency: z.currency || 'TRY',
        code: l?.account ?? '',
        codeName: l?.account_name ?? '',
        codeCount: l ? 1 : 0,
        codeOrigin: l ? 'assigned' : 'setting',
        confidence: null,
        reason: '',
        reasonCode: '',
        pending: [],
        suggestions: [],
        status,
        draft,
        receipt: z.receipt_uuid ?? null,
        hasFile: false,
        sourceApproved: z.approval_status === 'approved',
        createdAt: z.created_at ?? null,
        fromTaxpayer: isTaxpayerCapture(z.source_system),
        checks: [...(z.warnings ?? []), ...(z.read_checks ?? []), ...(z.breakdown_mismatch ? ['BREAKDOWN_MISMATCH'] : [])],
      }),
    );
  }

  for (const b of src.bank ?? []) {
    const entry = draftBy.get(keyOf('bank_transaction', b.uuid));
    const draft = draftOf(entry) ?? (b.journal_draft_uuid ? { uuid: b.journal_draft_uuid, status: 'draft' as const, entryNo: 0 } : null);
    const code = b.account_code ?? '';
    out.push(
      finish({
        kind: 'bank',
        source: 'bank_transaction',
        uuid: b.uuid,
        date: b.transaction_date ?? null,
        number: b.cash_box_name ?? '',
        party: b.counterparty_name ?? '',
        description: b.description ?? '',
        amount: b.amount ?? null,
        currency: b.currency || 'TRY',
        direction: b.direction === 'A' ? 'in' : 'out',
        code,
        codeName: b.account_name ?? '',
        codeCount: code ? 1 : 0,
        codeOrigin: !code ? 'none' : b.status === 'suggested' ? 'suggested' : 'assigned',
        confidence: b.status === 'suggested' && b.confidence ? Number(b.confidence) : null,
        reason: b.reason ?? '',
        reasonCode: b.reason_code ?? '',
        pending: [],
        suggestions: [],
        status: draftStatus(
          draft,
          b.status === 'approved' || b.status === 'drafted' ? 'approved' : b.status === 'suggested' && code ? 'suggested' : 'needs_code',
        ),
        draft,
        receipt: null,
        hasFile: false,
        sourceApproved: false,
        createdAt: null,
        fromTaxpayer: false,
        checks: b.needs_sub_account && b.status !== 'drafted' && b.status !== 'approved' ? ['NEEDS_SUB_ACCOUNT'] : [],
      }),
    );
  }

  // Tarihe göre (web ile aynı); "Yeni" fişleri ekran başa alır.
  out.sort(
    (a, b) =>
      (a.date ?? '').slice(0, 10).localeCompare((b.date ?? '').slice(0, 10)) ||
      a.number.localeCompare(b.number, 'tr', { numeric: true }) ||
      a.key.localeCompare(b.key),
  );
  return out;
}

/** Mükellefin çekip gönderdiği fiş (uygulama ya da WhatsApp yüklemesi). */
export function isTaxpayerCapture(sourceSystem: string | null | undefined): boolean {
  return sourceSystem === 'receipt_capture';
}

export type RecordTabCount = { tab: RecordKind | ''; total: number; attention: number };

/** Sekme sayıları: "Tümü" ve türler (boş tür 0). */
export function recordTabCounts(records: readonly MonthRecord[]): RecordTabCount[] {
  const per = RECORD_KINDS.map((k) => {
    const list = records.filter((r) => r.kind === k);
    return { tab: k as RecordKind | '', total: list.length, attention: list.filter(needsAttention).length };
  });
  return [{ tab: '', total: per.reduce((n, x) => n + x.total, 0), attention: per.reduce((n, x) => n + x.attention, 0) }, ...per];
}

export type RecordFilter = { kind: RecordKind | ''; attention: boolean; search: string };

export function filterRecords(records: readonly MonthRecord[], f: RecordFilter): MonthRecord[] {
  const q = f.search.trim().toLocaleLowerCase('tr-TR');
  return records.filter((r) => {
    if (f.kind && r.kind !== f.kind) return false;
    if (f.attention && !needsAttention(r)) return false;
    if (!q) return true;
    return [r.number, r.party, r.description, r.code, r.codeName, r.amount ?? ''].join(' ').toLocaleLowerCase('tr-TR').includes(q);
  });
}

/** Onaylanabilir: aktarılmamış, onaylanmamış, engelleyen uyarısız ve kodlu (Z raporu kodunu ayarlardan alır). */
export function canApprove(r: MonthRecord): boolean {
  if (r.status === 'approved' || r.status === 'transferred') return false;
  if (blocking(r)) return false;
  return r.status === 'suggested' || r.codeOrigin === 'setting';
}

/** Kodu bu ekrandan değişen kayıt (Z raporunun kodu fiş ayarlarından gelir). */
export function canChangeCode(r: MonthRecord): boolean {
  if (r.status === 'transferred' || r.status === 'approved') return false;
  return r.source === 'invoice' || r.source === 'expense' || r.source === 'bank_transaction';
}

/** Kodu değiştirme yetkisi: masraf masraf ucundan, öbürleri fiş yazma yetkisiyle. */
export function codePermission(r: Pick<MonthRecord, 'source'>): string {
  return r.source === 'expense' ? 'tenant.receipts.write' : 'tenant.journals.write';
}

const EXPENSE_SOURCE: Record<string, string> = {
  category: 'Kategorinin hesabı',
  plan: 'Kategorinin hesabı mükellefin planına eşlendi',
  vendor_memory: 'Bu satıcının son onaylı masrafındaki hesap',
  taxpayer_memory: 'Mükellefin aynı kategorideki son onaylı masrafının hesabı',
  rule: 'Bu satıcı için kabul ettiğiniz fiş kuralının hesabı',
  manual: 'Hesap kodu elle girildi',
};

const BANK_REASON: Record<string, string> = {
  MANUAL: 'Müşavir elle seçti',
  ALIAS: 'Bu karşı taraf için daha önce seçilen hesap',
  INVOICE_CARI: 'Eşleşen faturanın carisi',
  INVOICE_CARI_CONFLICT: 'Eşleşen faturanın carisi; bu karşı taraf için daha önce başka hesap seçilmişti, kontrol edin',
  TAX_ID_CARI: 'VKN/TCKN ile bulunan cari',
  KIND_DEFAULT: 'İşlem türünün olağan hesabı',
  KIND_DEFAULT_PICK_SUB: 'İşlem türüne göre; cari bulunamadı, alt hesap seçilmeli',
  MARKETPLACE: 'Pazaryeri ödemesi',
  OTHER: 'Önerilen hesap',
};

/** Önerinin gerekçesi: kod Türkçe metne çevrilir, yoksa saklanan metin. */
export function reasonText(r: Pick<MonthRecord, 'source' | 'reason' | 'reasonCode' | 'codeOrigin'>): string {
  if (r.reasonCode) {
    const t = r.source === 'expense' ? EXPENSE_SOURCE[r.reasonCode] : r.source === 'bank_transaction' ? BANK_REASON[r.reasonCode] : undefined;
    if (t) return t;
  }
  if (r.reason) return r.reason;
  if (r.codeOrigin === 'setting') return 'Z raporunun hesapları mükellefin fiş ayarlarından gelir.';
  return '';
}

/** Süre: 453 dk → "7 sa 33 dk" (web'deki emek gösterimiyle aynı). */
export function durationLabel(minutes: number): string {
  const m = Math.max(0, Math.round(minutes));
  const h = Math.floor(m / 60);
  const r = m % 60;
  if (!h) return `${r} dk`;
  return r ? `${h} sa ${r} dk` : `${h} sa`;
}
