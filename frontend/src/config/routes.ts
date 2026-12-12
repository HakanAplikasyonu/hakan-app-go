/** Mükellef özetinde açık belge istekleri bölümünün çapası (#563). */
export const DOC_TASKS_ANCHOR = "belge-istekleri";
/**
 * Mükellef özetinde seçili gösterilen belge isteği: `?istek=<uuid>`. Satır
 * vurgulanır ve görünür olur; genel listeye değil isteğin kendisine gidilir.
 */
export const DOC_TASK_PARAM = "istek";
/** Fişler ekranında taslak fiş kontrolü ve aktarım bölümleri (#566). */
export const DRAFTS_ANCHOR = "taslak-fisler";
export const EXPORT_ANCHOR = "aktarim";
/** Fişler ekranında programa aktarım geçmişi (#574). */
export const TRANSFERS_ANCHOR = "programa-aktarim";
/** Fişler ekranında çıktı geçmişi: "Luca'ya yükledim" burada (#780). */
export const EXPORT_HISTORY_ANCHOR = "cikti-gecmisi";
/** Rapor ekranında KDV bildirimi kartı (#780). */
export const VAT_NOTICE_ANCHOR = "kdv-bildirimi";

export const routes = {
  public: {
    root: "/",
    health: "/health",
    share: {
      slug: (slug: string) => `/share/${slug}`,
      signed: (token: string) => `/share/s/${token}`,
    },
  },
  /**
   * Sistemin asıl misafir sayfaları (#890). Kayıt sayfası yalnızca
   * `/platform/register` altında var; eski `/platform/*` adresleri de
   * çalışmaya devam eder (`legacyGuest`).
   */
  guest: {
    login: "/login",
    register: "/platform/register",
    forgotPassword: "/forgot-password",
    resetPassword: "/reset-password",
    verifyEmail: "/verify-email",
  },
  /** Eski misafir adresleri; korumasız kalmalı (auth.ts). */
  legacyGuest: {
    login: "/platform/login",
    forgotPassword: "/platform/forgot-password",
    resetPassword: "/platform/reset-password",
    verifyEmail: "/platform/verify-email",
  },
  cms: {
    root: "/",
    home: "/",
    profile: {
      root: "/profile",
      password: "/profile/password",
      preferences: "/profile/preferences",
    },
  },
  platform: {
    root: "/platform",
    home: "/platform",
    /** Platform (süper admin) girişi; çıkışta platform kullanıcısı buraya. */
    login: "/platform/login",
    /**
     * System Settings shell (`/platform/settings/*`). Platform admin pages
     * live here behind one grouped sub-sidebar (`settingsNav`). The legacy
     * top-level URLs redirect permanently via `next.config.ts`.
     */
    settings: {
      root: "/platform/settings",
      system: "/platform/settings/system",
      environment: "/platform/settings/environment",
      general: "/platform/settings/general",
      maintenance: "/platform/settings/maintenance",
      integrations: "/platform/settings/integrations",
      roles: "/platform/settings/roles",
      activity: "/platform/settings/activity",
      logs: "/platform/settings/logs",
      storage: "/platform/settings/storage",
      access: "/platform/settings/access",
      auth: "/platform/settings/auth",
      imports: "/platform/settings/imports",
      exports: "/platform/settings/exports",
    },
    roles: {
      root: "/platform/settings/roles",
      create: "/platform/settings/roles/create",
      detail: (uuid: string) => `/platform/settings/roles/${uuid}`,
      edit: (uuid: string) => `/platform/settings/roles/${uuid}/edit`,
    },
    users: {
      root: "/platform/users",
      create: "/platform/users/create",
      detail: (uuid: string) => `/platform/users/${uuid}`,
      edit: (uuid: string) => `/platform/users/${uuid}/edit`,
    },
    organizations: {
      root: "/platform/organizations",
      create: "/platform/organizations/create",
      detail: (uuid: string) => `/platform/organizations/${uuid}`,
    },
    notifications: {
      root: "/platform/notifications",
      detail: (uuid: string) => `/platform/notifications/${uuid}`,
    },
    imports: {
      root: "/platform/settings/imports",
      detail: (uuid: string) => `/platform/settings/imports/${uuid}`,
    },
    exports: {
      root: "/platform/settings/exports",
      detail: (uuid: string) => `/platform/settings/exports/${uuid}`,
    },
    access: {
      root: "/platform/settings/access",
    },
    authSettings: {
      root: "/platform/settings/auth",
    },
    integrations: {
      root: "/platform/settings/integrations",
      github: "/platform/settings/integrations?tab=github",
      google: "/platform/settings/integrations?tab=google",
      facebook: "/platform/settings/integrations?tab=facebook",
      apple: "/platform/settings/integrations?tab=apple",
    },
    activity: {
      root: "/platform/settings/activity",
    },
    logs: {
      root: "/platform/settings/logs",
    },
    storage: {
      root: "/platform/settings/storage",
    },
    profile: {
      root: "/platform/profile",
      password: "/platform/profile/password",
      preferences: "/platform/profile/preferences",
    },
  },
  /** Organization (tenant) shell — mounted only when tenancy is enabled. */
  tenant: {
    /** Organization picker for users with several memberships. */
    picker: "/t",
    /** Paraşüt OAuth dönüşü; PARASUT_REDIRECT_URL bu yolu gösterir (#518). */
    parasutCallback: "/parasut/callback",
    home: (slug: string) => `/t/${encodeURIComponent(slug)}`,
    /** Profil, ofis kabuğunun içinde (#890 C). */
    profile: (slug: string) => `/t/${encodeURIComponent(slug)}/profil`,
    profilePassword: (slug: string) =>
      `/t/${encodeURIComponent(slug)}/profil/sifre`,
    profilePreferences: (slug: string) =>
      `/t/${encodeURIComponent(slug)}/profil/tercihler`,
    members: (slug: string) => `/t/${encodeURIComponent(slug)}/members`,
    roles: (slug: string) => `/t/${encodeURIComponent(slug)}/roles`,
    settings: (slug: string) => `/t/${encodeURIComponent(slug)}/settings`,
    /** Ofis web sitesi (O1): kurucu, önizleme ve yayın. */
    site: (slug: string) => `/t/${encodeURIComponent(slug)}/site`,
    /** Mevzuat akışı: Resmî Gazete maddeleri, onayla ve hazırla (#1167). */
    legislation: (slug: string) => `/t/${encodeURIComponent(slug)}/mevzuat`,
    brandKit: (slug: string) =>
      `/t/${encodeURIComponent(slug)}/kurumsal-kimlik`,
    /** Office setup wizard (issue #273). */
    setup: (slug: string) => `/t/${encodeURIComponent(slug)}/setup`,
    taxpayers: (slug: string) => `/t/${encodeURIComponent(slug)}/taxpayers`,
    /** Ofis geneli geçmiş dönem takibi (#780 C). */
    lateDocuments: (slug: string) =>
      `/t/${encodeURIComponent(slug)}/late-documents`,
    /** Ay başı belge toplama: eksik ekstre, Z, masraf, fatura (#780). */
    // `engagement` verilirse o mükellefe süzülür (Co-pilot zinciri, #802).
    documentCollection: (
      slug: string,
      period?: string,
      engagementUuid?: string,
    ) => {
      const q = new URLSearchParams();
      if (period) q.set("period", period);
      if (engagementUuid) q.set("engagement", engagementUuid);
      const s = q.toString();
      return `/t/${encodeURIComponent(slug)}/document-collection${s ? `?${s}` : ""}`;
    },
    /** Ofis geneli e-Defter takibi: mükellef × dönem (#1167). */
    edefter: (slug: string) => `/t/${encodeURIComponent(slug)}/e-defter`,
    /** e-Tebligat takibi (#955). */
    officialNotices: (slug: string) =>
      `/t/${encodeURIComponent(slug)}/official-notices`,
    /** Ofisin beyan dönemi: mükellef bazında KDV1 / MUHSGK durumu (#575). */
    taxReturns: (slug: string) => `/t/${encodeURIComponent(slug)}/tax-returns`,
    /** "Mükellef ekle": consent requests the office sent (issue #7). */
    taxpayerRequests: (slug: string) =>
      `/t/${encodeURIComponent(slug)}/taxpayer-requests`,
    invoices: (slug: string) => `/t/${encodeURIComponent(slug)}/invoices`,
    /** Faturalar, bir mükellefe süzülmüş (engagement seçici, #142). */
    invoicesFor: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/invoices?taxpayer=${encodeURIComponent(engagementUuid)}`,
    /** Office invoice detail; `engagement` selects whose invoice (#142). */
    invoice: (slug: string, id: string, engagement?: string) =>
      `/t/${encodeURIComponent(slug)}/invoices/${encodeURIComponent(id)}${engagement ? `?taxpayer=${encodeURIComponent(engagement)}` : ""}`,
    warnings: (slug: string) => `/t/${encodeURIComponent(slug)}/warnings`,
    /** Mükellef raporları: toplu e-posta ve gönderim geçmişi (#386). */
    reports: (slug: string) => `/t/${encodeURIComponent(slug)}/reports`,
    /** Efor / adam-saat raporu: mükellef başına süre, maliyet, puantaj (#1167). */
    effort: (slug: string) => `/t/${encodeURIComponent(slug)}/effort`,
    command: (slug: string) => `/t/${encodeURIComponent(slug)}/command`,
    /** Co-pilot: sıradaki iş akışı ve komut çubuğu (#392). */
    copilot: (slug: string) => `/t/${encodeURIComponent(slug)}/copilot`,
    review: (slug: string) => `/t/${encodeURIComponent(slug)}/review`,
    /** Yapılacaklar (#1167): öneriler ve uyarılar mükellefe göre. */
    todo: (slug: string) => `/t/${encodeURIComponent(slug)}/todo`,
    /**
     * Gelen kutusu (#780 b): İnceleme ekranının ikinci görünümü. Sabit
     * adres; `period` (YYYY-MM) ve `type` verilebilir.
     */
    inbox: (slug: string, q: { period?: string; type?: string } = {}) =>
      `/t/${encodeURIComponent(slug)}/review?view=inbox${q.period ? `&period=${encodeURIComponent(q.period)}` : ""}${q.type ? `&type=${encodeURIComponent(q.type)}` : ""}`,
    upload: (slug: string) => `/t/${encodeURIComponent(slug)}/upload`,
    /** Journal drafts and Luca / Zirve export (issue #143). */
    journals: (slug: string) => `/t/${encodeURIComponent(slug)}/journals`,
    /** Luca önizleme: a period's vouchers in Luca's columns, before transfer. */
    journalsPreview: (slug: string, period?: string) =>
      `/t/${encodeURIComponent(slug)}/journals/preview${period ? `?period=${encodeURIComponent(period)}` : ""}`,
    /** Ofis geneli bekleyen ve son programa aktarımlar (#574). */
    transfers: (slug: string) => `/t/${encodeURIComponent(slug)}/transfers`,
    /** One engagement; opens on its documents. */
    engagement: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}`,
    /** Mükellef özetindeki açık belge istekleri listesi (#563). */
    engagementDocTasks: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}#${DOC_TASKS_ANCHOR}`,
    /** Tek bir belge isteği: mükellef özetinde o satır vurgulu açılır. */
    engagementDocTask: (slug: string, engagementUuid: string, task: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}?${DOC_TASK_PARAM}=${encodeURIComponent(task)}#${DOC_TASKS_ANCHOR}`,
    /** Mizan hafızası: account plan, rule candidates, rules (#310). */
    accountPlan: (slug: string) =>
      `/t/${encodeURIComponent(slug)}/account-plan`,
    /** Rehber: ilk kurulum, her ay yapılanlar ve adım adım tur. */
    guide: (slug: string) => `/t/${encodeURIComponent(slug)}/guide`,
    /** Desktop agents of the office (#285). */
    agents: (slug: string) => `/t/${encodeURIComponent(slug)}/agents`,
    /** WhatsApp Web extension: pairing, saved files, chat links (#388). */
    whatsapp: (
      slug: string,
      q: { taxpayer?: string; status?: string } = {},
    ) => {
      const params = new URLSearchParams();
      if (q.taxpayer) params.set("taxpayer", q.taxpayer);
      if (q.status) params.set("status", q.status);
      const qs = params.toString();
      return `/t/${encodeURIComponent(slug)}/whatsapp${qs ? `?${qs}` : ""}`;
    },
    /** İletişim: toplu SMS / e-posta ve mükellef grupları (#780). */
    communication: (slug: string) =>
      `/t/${encodeURIComponent(slug)}/communication`,
    /**
     * Ay ekranı (#1167): mükellefin seçili ayı tek ekranda (Luca
     * önizlemesi, sorunlar, yükleme, aktarım). `opts.problems` "Sorunlu"
     * süzgecini açar.
     */
    engagementMonth: (
      slug: string,
      engagementUuid: string,
      opts: { period?: string; problems?: boolean } = {},
    ) => {
      const q = new URLSearchParams();
      if (opts.period) q.set("period", opts.period);
      if (opts.problems) q.set("sorunlu", "1");
      const qs = q.toString();
      return `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/month${qs ? `?${qs}` : ""}`;
    },
    /** Documents + history consents of one engagement (issue #8). */
    engagementDocuments: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/documents`,
    /** Belge arşivi: faaliyet belgesi, ticaret sicil, İSG … (#669 I). */
    engagementArchive: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/archive`,
    /** Defterler: işletme defteri ve e-defter dosyaları (#780). */
    engagementLedgers: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/ledgers`,
    /** Faturalar sekmesi: mükellef detayı içinde fatura listesi (#468). */
    engagementInvoices: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/invoices`,
    /** Mükellef detayı içinde fatura ayrıntısı; sekme çubuğu korunur (#468). */
    engagementInvoice: (slug: string, engagementUuid: string, id: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/invoices/${encodeURIComponent(id)}`,
    /** Uyarılar sekmesi: mükellefin uyarıları (#468). */
    engagementWarnings: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/warnings`,
    /** Mükellefin açık engelleyici uyarıları (#562, #567). */
    engagementBlockers: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/warnings?severity=blocker`,
    /** Fişler sekmesi: mükellefin yevmiye taslakları ve çıktısı (#468). */
    engagementJournals: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/journals`,
    /** Mükellefin Luca önizlemesi: dönemin fişleri tek listede, aktarımdan önce. */
    engagementJournalsPreview: (
      slug: string,
      engagementUuid: string,
      period?: string,
    ) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/journals/preview${period ? `?period=${encodeURIComponent(period)}` : ""}`,
    /** İnceleme sekmesi: mükellefin öneri kuyruğu (#468). */
    engagementReview: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/review`,
    /** Bir mükellefin gelen kutusu (#780 b). */
    engagementInbox: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/review?view=inbox`,
    /** Yüklemeler sekmesi: mükellefin UBL yüklemeleri (#468). */
    engagementUpload: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/upload`,
    /** Bank transactions of one engagement (#329). */
    engagementBank: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/bank`,
    /** Personel, bordro ve SGK of one engagement (#382). */
    engagementPayroll: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/payroll`,
    /** KDV1, MUHSGK ve Ba/Bs beyan önizlemesi (#390). */
    engagementTaxReturns: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/tax-returns`,
    /** Easytrade sync, financial transactions and Z reports (#385). */
    engagementEasytrade: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/easytrade`,
    /** Mükellefe özgü dış bağlantılar: banka web servisi, Easytrade … (#518). */
    engagementConnections: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/connections`,
    /** Genel Excel / CSV içe aktarma sihirbazı (#395, #518). */
    engagementExcelImports: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/excel-imports`,
    /** Mükellef ayarları (#1167): fiş hesapları, araçlar, fatura düzeni … */
    engagementSettings: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/settings`,
    /** SGK borcu yoktur yazısı: işyerleri, görev ve güvenlik kodu (#925). */
    engagementSgk: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/sgk`,
    /** KVKK ilgili kişi talepleri (#193, #518). */
    engagementPrivacy: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/privacy`,
    /** Expenses (masraf) of one engagement (#384). */
    engagementExpenses: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/expenses`,
    /** Mutabakat panosu: mizan – kaynak ve cari mutabakat (#389). */
    engagementReconciliation: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/reconciliation`,
    /** İşletme hesabı: işletme defteri / serbest meslek gelir-gider (#780). */
    engagementOperatingAccount: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/operating-account`,
    /** Mükellef mizanı: yüklenen Luca mizanı, Excel / PDF (#669 E). */
    engagementTrialBalance: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/trial-balance`,
    /** Geçmiş dönem takibi: kapanıştan sonra gelen belgeler (#780 C). */
    engagementLateDocuments: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/late-documents`,
    /** Yabancı hizmet faturaları ve KDV2 (#780 A1). */
    engagementForeignInvoices: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/foreign-invoices`,
    /** e-Müstahsil makbuzları of one engagement (#1167). */
    engagementMustahsil: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/e-mustahsil`,
    /** Z reports (ÖKC gün sonu) of one engagement (#384). */
    engagementZReports: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/z-reports`,
    /** Template-based petitions of one engagement (issue #56). */
    engagementPetitions: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/petitions`,
    /** Mükellef raporu: dörtlü grafik, PDF, e-posta (#386). */
    engagementReport: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/report`,
    /** İletişim geçmişi: mükellefe giden SMS ve e-postalar, kanıtıyla (#780 D). */
    engagementCommunications: (slug: string, engagementUuid: string) =>
      `/t/${encodeURIComponent(slug)}/engagements/${encodeURIComponent(engagementUuid)}/communications`,
  },
  /** Mükellef (taxpayer) shell — company users invited by an office. */
  taxpayer: {
    /** Company picker for users with several companies. */
    picker: "/m",
    home: (uuid: string) => `/m/${encodeURIComponent(uuid)}`,
    /** Profil, mükellef kabuğunun içinde (#890 C). */
    profile: (uuid: string) => `/m/${encodeURIComponent(uuid)}/profil`,
    invoices: (uuid: string) => `/m/${encodeURIComponent(uuid)}/invoices`,
    invoice: (uuid: string, invoice: string) =>
      `/m/${encodeURIComponent(uuid)}/invoices/${encodeURIComponent(invoice)}`,
    requests: (uuid: string) => `/m/${encodeURIComponent(uuid)}/requests`,
    receipts: (uuid: string) => `/m/${encodeURIComponent(uuid)}/receipts`,
    uploads: (uuid: string) => `/m/${encodeURIComponent(uuid)}/uploads`,
    /** Aylık / yıllık rapor (#386). */
    report: (uuid: string) => `/m/${encodeURIComponent(uuid)}/report`,
    /** Bordro PDF'leri, salt okuma (#382). */
    payroll: (uuid: string) => `/m/${encodeURIComponent(uuid)}/payroll`,
    /** e-Tebligat takibi (#955). */
    officialNotices: (uuid: string) =>
      `/m/${encodeURIComponent(uuid)}/official-notices`,
    /** Müşavirin paylaştığı arşiv belgeleri, salt okuma (#682). */
    archive: (uuid: string) => `/m/${encodeURIComponent(uuid)}/archive`,
  },
  /** Organization invitation link (public; the token is the credential). */
  invite: (token: string) => `/invite/${encodeURIComponent(token)}`,
  /** Mükellef invitation link sent by an office (public). */
  inviteTaxpayer: (token: string) => `/invite/m/${encodeURIComponent(token)}`,
  /** Cari mutabakat mektubu yanıt bağlantısı (#389, public). */
  reconciliationResponse: (token: string) =>
    `/mutabakat/${encodeURIComponent(token)}`,
  /** Consent link an office's add-mükellef request emails (public). */
  consent: (token: string) => `/consent/${encodeURIComponent(token)}`,
  /**
   * Public KVKK text (issue #57): current version, or `version` (what
   * someone accepted) in `lang`.
   */
  legal: (kind: string, opts: { version?: number; lang?: string } = {}) => {
    const q = new URLSearchParams();
    if (opts.version) q.set("version", String(opts.version));
    if (opts.lang) q.set("lang", opts.lang);
    const qs = q.toString();
    return `/legal/${encodeURIComponent(kind)}${qs ? `?${qs}` : ""}`;
  },
  /** Public privacy notice of the WhatsApp Web extension (#780). */
  whatsappExtensionPrivacy: () => "/gizlilik/whatsapp-uzantisi",
  /** Public usage guides (#274, docs/kullanim/). */
  help: {
    index: () => "/yardim",
    /** Kullanıcıyı rolünün kılavuzuna yönlendirir (#522). */
    mine: () => "/yardim/benim",
    guide: (slug: string) => `/yardim/${encodeURIComponent(slug)}`,
  },
  errors: {
    unauthorized: "/unauthorized",
    forbidden: "/forbidden",
  },
} as const;

type NestedRoutes<T> = T extends string
  ? T
  : T extends (...args: never[]) => infer R
    ? R extends string
      ? R
      : never
    : T extends Record<string, unknown>
      ? NestedRoutes<T[keyof T]>
      : never;

export type AppRoute = NestedRoutes<typeof routes>;
