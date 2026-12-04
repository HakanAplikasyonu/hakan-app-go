// Uydurma ofis. Gerçek kişi, firma, vergi no ya da sunucu yoktur.
const today = (h: number, m: number) => {
  const d = new Date();
  d.setHours(h, m, 0, 0);
  return d.toISOString();
};
export const TAXPAYERS = ['Akçay Tekstil Ltd. Şti.', 'Beyaz Çınar Gıda A.Ş.', 'Deniz Kırtasiye', 'Efe Yapı Malzemeleri Ltd. Şti.', 'Güneş Oto Servis', 'Lale Çiçekçilik'];

const step = (seq: number, key: string, title: string, state: string, extra = {}) => ({seq, key, title, state, at: new Date(Date.now() - (12 - seq) * 2300).toISOString(), ...extra});

export function installFake(state: string, page: string) {
  localStorage.setItem('hakan.layout', JSON.stringify({landing: page}));
  localStorage.setItem('hakan.setup.skipped', JSON.stringify(state !== 'setup-start'));
  const empty = state === 'empty';
  const signedIn = state !== 'setup';
  const running = state === 'running' || state === 'code';
  const recent = empty ? [] : [
    {task_uuid: 't1', kind: 'luca_voucher_import', taxpayer: TAXPAYERS[1], outcome: 'done', reason: '42 fiş Luca Fiş Listesi’nde görüldü', at: today(1, 10)},
    {task_uuid: 't2', kind: 'luca_trial_balance_export', taxpayer: TAXPAYERS[3], outcome: 'done', reason: 'Kasım mizanı alındı', at: today(0, 52)},
    {task_uuid: 't3', kind: 'luca_voucher_import', taxpayer: TAXPAYERS[4], outcome: 'needs_check', reason: 'Dönem Luca’da kapalı. Hiçbir fiş yazılmadı', at: today(0, 31)},
  ];
  localStorage.setItem('hakan.history', JSON.stringify(empty ? [] : [
    {at: today(1, 22), name: 'elektrik-faturasi-kasim.pdf', taxpayer: TAXPAYERS[0], outcome: 'uploaded', reason: ''},
    {at: today(1, 21), name: 'banka-ekstresi-kasim.xlsx', taxpayer: TAXPAYERS[0], outcome: 'uploaded', reason: ''},
    {at: today(0, 12), name: 'kira-makbuzu.jpg', taxpayer: TAXPAYERS[2], outcome: 'duplicate', reason: ''},
  ]));
  const agent = {
    base_url: 'https://hakan.example', signed_in: signedIn, running: signedIn && state !== 'setup-computer', agent_name: 'Ön büro',
    organization: {uuid: 'o1', slug: 'ornek', name: 'Örnek Müşavirlik'}, last_heartbeat: new Date().toISOString(),
    watches: empty || state.startsWith('setup') ? [] : [
      {path: 'C:\\Belgeler\\Akçay Tekstil', engagement_uuid: 'e0', taxpayer_title: TAXPAYERS[0], activity: {uploaded: 128, last_upload_at: today(1, 22)}},
      {path: 'C:\\Belgeler\\Deniz Kırtasiye', engagement_uuid: 'e2', taxpayer_title: TAXPAYERS[2], activity: {uploaded: 41, last_upload_at: today(0, 12)}},
    ],
    transfer_targets: [], transfer: {recent: []},
  };
  const helper = {
    enabled: !empty, always_on: true, login: {saved: !empty},
    browser: {open: !empty, signed_in: !empty && state !== 'code', hidden: true, waiting: state === 'code' ? 'login_code' : ''},
    office: {known: true, consent: empty ? null : {given_at: today(0, 1), given_by_name: 'Ofis yöneticisi'}, runner: {name: 'Ön büro', online: true}},
    map: {version: '12', source: 'server'},
    current: running ? {task_uuid: 'c1', kind: 'luca_voucher_import', taxpayer: TAXPAYERS[0], position: 1, total: 3, step: 5, steps: 9, message: 'Dosya yükleniyor', waiting: state === 'code' ? 'login_code' : ''} : null,
    recent, login_required: state === 'code',
  };
  const events = running ? [
    step(1, 'open', 'Luca açıldı', 'done'), step(2, 'firm', 'Firma vergi numarasıyla doğrulandı', 'done'), step(3, 'period', 'Dönem seçildi: Kasım 2026', 'done'),
    step(4, 'screen', 'Fiş aktarım ekranı açıldı', 'done'), step(5, 'upload', 'Dosya yükleniyor', 'started'),
  ] : [];
  const guide = ['Luca’ya bağlan', 'Firma ve dönemi bul', 'Fiş aktar', 'Mizan al', 'Bordro al'].map((title, i) => ({id: `s${i}`, title, explain: 'Ekranı açar, düğmeleri çerçeveler ve ne yapacağını söyler.', known: i !== 4}));
  const plan = [
    ['open', 'Luca penceresini aç', 'Önde bir tarayıcı açılır.'], ['firm', 'Firma seçimini bul', 'Üstteki şirket kutusu.'], ['period', 'Dönem seçimini bul', 'Şirket kutusunun yanındaki dönem.'],
    ['list', 'Fiş Listesi’ni aç', 'Menüden Fiş Listesi’ne girer.'], ['filter', 'Tarih aralığını göster', 'Yalnız çerçeveler, değiştirmez.'], ['cut', 'Fiş Kes düğmesini göster', 'Burada basacağım der, basmaz.'],
  ].map(([key, title, explain]) => ({key, title, explain}));
  const guideEvents = plan.slice(0, 4).flatMap((p, i) => [
    {seq: i * 2 + 1, key: p.key, title: p.title, state: 'started', place: i + 1, at: new Date(Date.now() - (5 - i) * 3000).toISOString(), expect: i === 3 ? 'Fiş Listesi başlığı' : undefined},
    ...(i < 3 ? [{seq: i * 2 + 2, key: p.key, title: p.title, state: 'done', place: i + 1, at: new Date(Date.now() - (5 - i) * 3000 + 1400).toISOString()}] : []),
  ]);
  const calls: Record<string, unknown> = {
    'agent.status': agent, 'agent.engagements': {items: TAXPAYERS.map((taxpayer_title, i) => ({uuid: `e${i}`, taxpayer_title}))},
    'agent.organizations': {organizations: [{uuid: 'o1', slug: 'ornek', name: 'Örnek Müşavirlik', status: 'active'}]},
    'helper.status': helper, 'helper.code_in_app': helper, 'helper.office': helper, 'helper.steps': {items: events, paused: false},
    'helper.login_code': {kind: 'picture', id: 'k1', image: CODE},
    'helper.sgk_status': {logins: [], recent: []}, 'gateway.status': {clients: []},
    'guide.list': {screens: guide},
    'guide.status': state === 'live' ? {status: {active: true, mode: 'check', title: 'Tam tur', speed: 'normal', paused: false, plan, window_open: true}, steps: guideEvents} : {status: {active: false, speed: 'normal', paused: false, plan: [], window_open: false}, steps: []},
  };
  const commands: Record<string, unknown> = {
    shell_settings: {autostart: true, paused: false}, update_status: {enabled: true, current: '0.5.0', channel: 'stable', state: 'up_to_date', available: null, notes: null, checked_at: today(0, 5), night_install: true},
    office_status: {web_url: 'https://hakan.example', open: false, download_dir: 'C:\\Belgeler\\İndirilenler'}, luca_login_status: {saved: !empty, customer: '000000', user: 'ORNEK'},
    sgk_logins_list: empty ? [] : [{engagement_uuid: 'e0', taxpayer_title: TAXPAYERS[0], sicil_suffix: '000'}], sidecar_status: {alive: true, ready: {version: '0.5.0'}, problem: null},
    permission_states: {notifications: 'granted', autostart: 'granted', folder_page: false},
  };
  let id = 0;
  Object.assign(window, {
    __TAURI_INTERNALS__: {
      transformCallback: () => ++id,
      invoke: async (cmd: string, args: {method?: string}) => {
        const r = cmd === 'sidecar_call' ? calls[args.method ?? ''] : commands[cmd];
        if (cmd.startsWith('plugin:event')) return ++id;
        return r === undefined ? null : structuredClone(r);
      },
    },
    __TAURI_EVENT_PLUGIN_INTERNALS__: {unregisterListener: () => undefined},
  });
}
const CODE = 'data:image/svg+xml,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 220 70"><rect width="220" height="70" fill="#eef1f8"/><path d="M0 50 C60 10 120 70 220 20" stroke="#9aa6c8" fill="none" stroke-width="2"/><text x="26" y="48" font-family="Georgia" font-size="38" letter-spacing="10" fill="#33406b" transform="rotate(-3 110 35)">ÖRNEK</text></svg>');
