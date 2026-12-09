//! HAKAN masaüstü kabuğu (Tauri v2). Bilinçli olarak ince tutuldu
//! (docs/01 §4.2, D5): pencere, OS anahtar zinciri, güncelleyici ve Go
//! sidecar'ın yaşam döngüsü. İş mantığı Go sidecar'dadır
//! (`desktop/sidecar`).

pub mod bridge;
mod credentials;
mod guide;
pub mod logmask;
mod office;
mod permissions;
mod secrets;
mod session;
mod sgk;
pub mod supervisor;
mod texts;
mod tray;
pub mod updater;

use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::{Arc, Mutex, RwLock};
use std::time::{Duration, Instant};

use serde_json::Value;
use tauri::ipc::Invoke;
use tauri::{AppHandle, Emitter, Manager, RunEvent, State, WindowEvent};
use tauri_plugin_autostart::{MacosLauncher, ManagerExt};
use tauri_plugin_shell::process::{CommandChild, CommandEvent};
use tauri_plugin_shell::ShellExt;

use bridge::{Bridge, LineBuffer, RpcError};
use credentials::{Credentials, LucaLogin, LucaLoginStatus};
use supervisor::{Backoff, Health, Mode};

/// Sidecar'ın ikili adı (`bundle.externalBin` ile aynı).
const SIDECAR: &str = "hakan-sidecar";

/// Ön yüzün çağırabileceği sidecar yöntemleri. Yeni yöntem (#51 yerel ajan)
/// eklenince buraya da yazılır; liste dışı istek sidecar'a ulaşmaz.
const ALLOWED_METHODS: &[&str] = &[
    "ping",
    "version",
    "ubl.inspect",
    "api.health",
    // Yerel ajan (#51). `auth.resume` listede yok: yalnızca kabuk, oturum
    // dosyasındaki belirteçle çağırır.
    "agent.status",
    "auth.login",
    "auth.logout",
    "agent.organizations",
    "agent.use_organization",
    "agent.engagements",
    "watch.add",
    "watch.remove",
    "watch.clear_errors",
    "watch.check",
    // Luca / Zirve aktarım klasörleri (#391).
    "transfer.add_target",
    "transfer.remove_target",
    "transfer.run",
    // Sürükle-bırak yükleme (tek program): mükellef + dönem + tür.
    "upload.drop",
    "source.test",
    "source.preview",
    // Luca yardımcısı (tasarım masaustu-luca-sgk, adım 2): HAKAN profilli
    // tarayıcı, Luca giriş penceresi, firma doğrulaması, görev yoklaması.
    "helper.status",
    "helper.start",
    "helper.stop",
    "helper.run_now",
    "helper.check_session",
    "helper.verify_company",
    "helper.logout_luca",
    // "Luca penceresini yeniden aç": Luca'ya gider, pencereyi öne getirir.
    "helper.reopen_luca",
    // Luca'nın giriş kodu HAKAN'da sorulur; Luca'yı göster / gizle.
    "helper.login_code",
    "helper.login_code_new",
    "helper.login_code_answer",
    "helper.show_luca",
    "helper.code_in_app",
    // Çalışan Luca görevini bu bilgisayardan iptal (onaydan sonra).
    "helper.cancel_task",
    // Adım motoru (#1031): adım kaydı, adımların arasında duraklatma, hiçbir
    // şeye basmayan ekran denetimi.
    "helper.steps",
    "helper.steps_pause",
    "helper.check_screens",
    // "Neler yapabiliyorum?" (#1036): örnek Luca'da gösterim, gerçek Luca'da
    // hiçbir şey kaydetmeyen denetim, onayla başlayan gerçek işin izlenmesi.
    "guide.list",
    "guide.status",
    "guide.start",
    "guide.pause",
    "guide.next",
    "guide.stop",
    "guide.speed",
    "guide.approve",
    "guide.close",
    // Ofis izni, aktarıcı bilgisayar. `helper.set_login` / `helper.clear_login`
    // listede yok: kayıtlı Luca girişini yalnızca kabuk, şifre kasasından
    // okuyup verir.
    "helper.office",
    "helper.consent",
    "helper.withdraw_consent",
    "helper.set_always_on",
    // "Luca ekranlarını tanıt" (keşif): yalnızca okur. `helper.discovery_export`
    // listede yok: dosyaya yalnızca kabuk yazar (`luca_screens_save`).
    "helper.discovery_start",
    // Önizleme salt okur; kayıt helper.discovery_capture (önizleme kimliğiyle).
    "helper.discovery_preview",
    "helper.discovery_capture",
    "helper.discovery_summary",
    "helper.discovery_send",
    "helper.discovery_stop",
    // SGK e-Borcu Yoktur (sözleşme 1.7): yalnızca durum. `helper.sgk_set_logins`,
    // `helper.sgk_register` ve `helper.sgk_unregister` listede yok: SGK
    // girişlerini yalnızca kabuk, şifre kasasından okuyup verir.
    "helper.sgk_status",
    // Luca ara katmanına bağlanan programlar: görmek, izin vermek, çıkarmak.
    // Eşleşme ve çağrı (`gateway.pair*`, `gateway.call`) arayüzden yapılmaz.
    "gateway.status",
    "gateway.client_approve",
    "gateway.client_remove",
];

const CALL_TIMEOUT: Duration = Duration::from_secs(30);

/// Windows güncellemesinde sidecar durdurulduktan sonra kurucu başlamadan
/// önce beklenen süre: süreç kapanıp `hakan-sidecar.exe` serbest kalsın
/// (denetim D2-1).
const SIDECAR_EXIT_WAIT: Duration = Duration::from_millis(800);

/// Oturum açılışında başlatılan uygulama bu argümanla açılır: pencere
/// gösterilmez, yalnızca tepside çalışır (#204).
const BACKGROUND_ARG: &str = "--background";

/// Ana pencerenin etiketi (tauri.conf.json).
const MAIN_WINDOW: &str = "main";

/// Ana pencere dışından gelen komutun yanıtı.
const IPC_DENIED: &str = "Bu pencereden uygulama komutu çağrılamaz.";

/// Uygulama komutları yalnızca ana pencereden (yerel arayüz) kabul edilir.
/// Tauri'nin ACL'i uygulama komutlarını denetlemez (uygulama manifesti yok);
/// ofis paneli uzak bir sayfa yüklediği için komutları burada reddedilir
/// (tek program, `office.rs`). Eklenti komutları zaten yalnızca
/// `capabilities/default.json`'daki "main" penceresine açık.
fn main_window_only<F>(handler: F) -> impl Fn(Invoke) -> bool + Send + Sync + 'static
where
    F: Fn(Invoke) -> bool + Send + Sync + 'static,
{
    move |invoke| {
        if office::ipc_allowed(invoke.message.webview().label()) {
            return handler(invoke);
        }
        log::warn!("komut reddedildi: {}", invoke.message.command());
        invoke.resolver.reject(IPC_DENIED);
        true
    }
}

struct SidecarState {
    bridge: RwLock<Option<Arc<Bridge>>>,
    child: Arc<Mutex<Option<CommandChild>>>,
    /// Son `ready` olayının verisi (sürüm, pid…).
    ready: Mutex<Option<Value>>,
    /// Her başlatmada artar; geç gelen eski kapanma olayları yok sayılır.
    generation: AtomicU64,
    /// Kabuğun istediği durum: çalışsın / duraklatıldı / kapanıyor (#204).
    mode: Mutex<Mode>,
    backoff: Mutex<Backoff>,
    started_at: Mutex<Instant>,
    /// Üst üste başlatma hatası ve kısa ömürlü kapanma (denetim O1, O2).
    health: Mutex<Health>,
    /// Sidecar'ın son hata satırı (maskelenmiş); kapanınca sağlığa yazılır.
    last_stderr: Mutex<String>,
}

impl Default for SidecarState {
    fn default() -> Self {
        Self {
            bridge: RwLock::default(),
            child: Arc::default(),
            ready: Mutex::default(),
            generation: AtomicU64::new(0),
            mode: Mutex::new(Mode::Running),
            backoff: Mutex::default(),
            started_at: Mutex::new(Instant::now()),
            health: Mutex::default(),
            last_stderr: Mutex::default(),
        }
    }
}

/// Güncelleyici durumu (#205). `cfg` derleme zamanında belirlenir; hatalıysa
/// güncelleyici kapalıdır ve ön yüz nedeni gösterir.
struct UpdaterState {
    cfg: Result<updater::Config, updater::Disabled>,
    status: Mutex<updater::Status>,
    /// İndirme / kurulum sürüyor mu? Aynı anda ikinci kurulum başlamaz.
    installing: AtomicBool,
}

fn start_sidecar(app: &AppHandle) -> Result<(), String> {
    let state = app.state::<SidecarState>();
    if let Some(old) = state.child.lock().unwrap().take() {
        let _ = old.kill();
    }
    *state.ready.lock().unwrap() = None;
    let generation = state.generation.fetch_add(1, Ordering::SeqCst) + 1;
    *state.started_at.lock().unwrap() = Instant::now();

    let data_dir = app.path().app_data_dir().map_err(|e| e.to_string())?;
    let (mut rx, child) = app
        .shell()
        .sidecar(SIDECAR)
        .map_err(|e| e.to_string())?
        .args(["--data-dir".as_ref(), data_dir.as_os_str()])
        .set_raw_out(true)
        .spawn()
        .map_err(|e| e.to_string())?;
    *state.child.lock().unwrap() = Some(child);
    state.health.lock().unwrap().on_spawned();
    *state.last_stderr.lock().unwrap() = String::new();
    // Bir süre sorunsuz çalışan süreç sağlıklı sayılır; sorun uyarısı kalkar.
    let stable_app = app.clone();
    tauri::async_runtime::spawn(async move {
        tokio::time::sleep(supervisor::STABLE_AFTER).await;
        let state = stable_app.state::<SidecarState>();
        let current = state.generation.load(Ordering::SeqCst) == generation;
        if current && current_bridge(&state).is_ok() {
            state.health.lock().unwrap().reset();
            emit_health(&stable_app);
        }
    });

    let child_ref = state.child.clone();
    let bridge = Arc::new(Bridge::new(Box::new(move |line| {
        let mut guard = child_ref.lock().unwrap();
        match guard.as_mut() {
            Some(c) => c.write(&line).map_err(|e| e.to_string()),
            None => Err("sidecar yok".into()),
        }
    })));
    *state.bridge.write().unwrap() = Some(bridge.clone());

    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        let mut lines = LineBuffer::default();
        while let Some(ev) = rx.recv().await {
            match ev {
                CommandEvent::Stdout(chunk) => {
                    for line in lines.push(&chunk) {
                        if let Some(ev) = bridge.on_line(&line) {
                            tray::on_sidecar_event(&app, &ev);
                            if ev.event == "upload" {
                                office::on_upload(&app, &ev.data);
                            }
                            if ev.event == "ready" {
                                *app.state::<SidecarState>().ready.lock().unwrap() =
                                    Some(ev.data.clone());
                                restore_logins(&app, bridge.clone());
                            }
                            if !handle_private_event(&app, &ev) {
                                let _ = app.emit("sidecar://event", ev);
                            }
                        }
                    }
                }
                CommandEvent::Stderr(chunk) => {
                    let text = String::from_utf8_lossy(&chunk);
                    log::info!("sidecar: {}", text.trim_end());
                    if let Some(line) = text.lines().rev().find(|l| !l.trim().is_empty()) {
                        let state = app.state::<SidecarState>();
                        *state.last_stderr.lock().unwrap() = logmask::mask(line);
                    }
                }
                CommandEvent::Error(e) => log::error!("sidecar: {e}"),
                CommandEvent::Terminated(p) => {
                    log::warn!("sidecar kapandı: code={:?} signal={:?}", p.code, p.signal);
                    bridge.on_exit();
                    tray::on_sidecar_exit(&app);
                    let _ = app.emit("sidecar://exit", p.code);
                    note_exit(&app, generation);
                    schedule_restart(&app, generation);
                    break;
                }
                _ => {}
            }
        }
    });
    Ok(())
}

/// Kapanan sidecar'ı geri çekilmeli olarak yeniden başlatır (#204). Kabuk
/// duraklatıldıysa ya da kapanıyorsa ya da bu süreç artık güncel değilse
/// hiçbir şey yapmaz.
fn schedule_restart(app: &AppHandle, generation: u64) {
    let state = app.state::<SidecarState>();
    let mode = *state.mode.lock().unwrap();
    if !supervisor::should_restart(mode, generation, state.generation.load(Ordering::SeqCst)) {
        return;
    }
    let ran = state.started_at.lock().unwrap().elapsed();
    let delay = state.backoff.lock().unwrap().on_exit(ran);
    log::warn!("sidecar {} sn sonra yeniden başlatılacak", delay.as_secs());
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        tokio::time::sleep(delay).await;
        let state = app.state::<SidecarState>();
        // Beklerken duraklatıldı, kapanıyor ya da elle başlatıldıysa vazgeç.
        let mode = *state.mode.lock().unwrap();
        if !supervisor::should_restart(mode, generation, state.generation.load(Ordering::SeqCst)) {
            return;
        }
        if let Err(e) = start_sidecar(&app) {
            log::error!("sidecar yeniden başlatılamadı: {e}");
            note_start_error(&app, &e);
            schedule_restart(&app, state.generation.load(Ordering::SeqCst));
        }
    });
}

/// Kabuğun istemediği kapanmayı sağlık sayacına yazar (denetim O2).
/// Duraklatma, çıkış ya da eski sürecin kapanması sayılmaz.
fn note_exit(app: &AppHandle, generation: u64) {
    let state = app.state::<SidecarState>();
    let mode = *state.mode.lock().unwrap();
    if !supervisor::should_restart(mode, generation, state.generation.load(Ordering::SeqCst)) {
        return;
    }
    let ran = state.started_at.lock().unwrap().elapsed();
    let detail = std::mem::take(&mut *state.last_stderr.lock().unwrap());
    state.health.lock().unwrap().on_exit(ran, &detail);
    emit_health(app);
}

/// Sidecar başlatılamadı (denetim O1): sayaca yazılır, yeniden denenir.
fn note_start_error(app: &AppHandle, err: &str) {
    let state = app.state::<SidecarState>();
    state.health.lock().unwrap().on_start_error(err);
    emit_health(app);
}

/// Sağlık sorununu (ya da sorun kalmadığını) ön yüze bildirir.
fn emit_health(app: &AppHandle) {
    let state = app.state::<SidecarState>();
    let problem = state.health.lock().unwrap().problem();
    let _ = app.emit("sidecar://health", problem);
}

/// Sidecar'ı durdurur ve yeniden başlatılmamasını sağlar.
fn stop_sidecar(app: &AppHandle, mode: Mode) {
    let state = app.state::<SidecarState>();
    *state.mode.lock().unwrap() = mode;
    let child = state.child.lock().unwrap().take();
    if let Some(child) = child {
        let _ = child.kill();
    }
}

/// İzlemeyi duraklatır ya da sürdürür (tepsi menüsü). Duraklatmak sidecar'ı
/// durdurur: klasör izleme, kuyruk ve sunucu bağlantısı birlikte durur.
fn set_paused(app: &AppHandle, paused: bool) -> Result<(), String> {
    if paused {
        stop_sidecar(app, Mode::Paused);
        let _ = app.emit("shell://paused", true);
        tray::on_paused(app, true);
        return Ok(());
    }
    let state = app.state::<SidecarState>();
    *state.mode.lock().unwrap() = Mode::Running;
    state.backoff.lock().unwrap().reset();
    state.health.lock().unwrap().reset();
    emit_health(app);
    let _ = app.emit("shell://paused", false);
    let res = start_sidecar(app);
    tray::on_paused(app, false);
    res
}

fn is_paused(app: &AppHandle) -> bool {
    *app.state::<SidecarState>().mode.lock().unwrap() == Mode::Paused
}

/// Ana pencereyi gösterir ve öne getirir.
fn show_main(app: &AppHandle) {
    if let Some(w) = app.get_webview_window(MAIN_WINDOW) {
        let _ = w.unminimize();
        let _ = w.show();
        let _ = w.set_focus();
    }
}

/// Uygulamadan gerçekten çıkar: sidecar durur, yeniden başlatılmaz.
fn quit(app: &AppHandle) {
    stop_sidecar(app, Mode::ShuttingDown);
    app.exit(0);
}

/// Otomatik başlatma seçiminin yazıldığı dosya (uygulama yapılandırma
/// klasöründe). Dosya yoksa kullanıcı hiç seçim yapmamıştır.
const AUTOSTART_FILE: &str = "autostart.json";

#[derive(serde::Serialize, serde::Deserialize)]
struct AutostartChoice {
    enabled: bool,
}

/// Kullanıcının kayıtlı seçimi; dosya yoksa ya da bozuksa `None`.
fn load_autostart_choice(dir: &std::path::Path) -> Option<bool> {
    let raw = std::fs::read(dir.join(AUTOSTART_FILE)).ok()?;
    serde_json::from_slice::<AutostartChoice>(&raw)
        .ok()
        .map(|c| c.enabled)
}

fn save_autostart_choice(dir: &std::path::Path, enabled: bool) -> std::io::Result<()> {
    std::fs::create_dir_all(dir)?;
    let body = serde_json::to_vec(&AutostartChoice { enabled })?;
    let tmp = dir.join(format!("{AUTOSTART_FILE}.tmp"));
    std::fs::write(&tmp, body)?;
    std::fs::rename(tmp, dir.join(AUTOSTART_FILE))
}

/// Otomatik başlatmayı açar ya da kapatır ve seçimi kaydeder: kullanıcı
/// kapattıysa açılışta yeniden açılmaz (denetim D2-7).
fn set_autostart(app: &AppHandle, enabled: bool) -> Result<(), String> {
    let launcher = app.autolaunch();
    let res = if enabled {
        launcher.enable()
    } else {
        launcher.disable()
    };
    res.map_err(|e| e.to_string())?;
    if let Ok(dir) = app.path().app_config_dir() {
        if let Err(e) = save_autostart_choice(&dir, enabled) {
            log::warn!("otomatik başlatma seçimi kaydedilemedi: {e}");
        }
    }
    Ok(())
}

/// Denetim D2-7: "Bilgisayar açılınca başlat" varsayılan açıktır. Kullanıcı
/// hiç seçim yapmadıysa (yeni ya da eski kurulum) açılışta bir kez açılır ve
/// seçim kaydedilir; kullanıcı kapattıysa dokunulmaz. Geliştirici
/// derlemesinde (debug) uygulanmaz.
fn apply_default_autostart(app: &AppHandle) {
    if cfg!(debug_assertions) {
        return;
    }
    let Ok(dir) = app.path().app_config_dir() else {
        return;
    };
    if load_autostart_choice(&dir).is_some() {
        return;
    }
    if let Err(e) = set_autostart(app, true) {
        log::warn!("otomatik başlatma varsayılan olarak açılamadı: {e}");
    }
}

/// Oturum olayları kabukta kalır: yenileme belirteci ön yüze hiç gitmez.
/// `true` dönerse olay ön yüze iletilmez. Hiçbir dal şifre kasasına gitmez.
fn handle_private_event(app: &AppHandle, ev: &bridge::Event) -> bool {
    let creds = app.state::<Arc<Credentials>>();
    match ev.event.as_str() {
        "auth.rotated" => {
            if let Some(t) = ev.data.get("refresh_token").and_then(Value::as_str) {
                creds.session_store(t);
            }
            true
        }
        // SGK şifreyi reddetti: tek deneme kuralı.
        "helper.sgk_rejected" => {
            sgk::on_rejected(&creds, &ev.data);
            false
        }
        // Luca kayıtlı bilgiyi reddetti (denetim O7): uygulama yeniden
        // açılınca da giriş denenmez.
        "helper.luca_rejected" => {
            creds.luca_mark_rejected();
            false
        }
        "auth.signed_out" => {
            log::info!("oturum kapandı; oturum dosyası siliniyor");
            creds.session_clear();
            false
        }
        _ => false,
    }
}

/// Sidecar hazır olunca oturumu sürdürür, kayıtlı Luca ve SGK girişlerini
/// belleğine verir. Kasa okuması sistem izin penceresinde bekleyebilir; bu
/// yüzden sidecar'ın olay döngüsünden ayrı çalışır.
fn restore_logins(app: &AppHandle, bridge: Arc<Bridge>) {
    let creds = app.state::<Arc<Credentials>>().inner().clone();
    tauri::async_runtime::spawn_blocking(move || {
        if let Some(token) = creds.session_to_resume() {
            tauri::async_runtime::spawn(resume_session(bridge.clone(), creds.clone(), token));
        }
        if let Some(login) = creds.luca_login() {
            tauri::async_runtime::spawn(push_luca_login(bridge.clone(), Some(login)));
        }
        tauri::async_runtime::block_on(sgk::restore(bridge, &creds));
    });
}

async fn resume_session(bridge: Arc<Bridge>, creds: Arc<Credentials>, token: String) {
    let params = serde_json::json!({ "refresh_token": token });
    if let Err(e) = bridge.call("auth.resume", params, CALL_TIMEOUT).await {
        log::warn!("oturum sürdürülemedi: {e}");
        if e.code == "SIGNED_OUT" {
            creds.session_clear();
        }
    }
}

/// Kayıtlı girişi sidecar belleğine verir ya da siler. Günlüğe yalnızca
/// hata kodu yazılır.
async fn push_luca_login(bridge: Arc<Bridge>, login: Option<LucaLogin>) {
    let params = match &login {
        Some(l) => serde_json::to_value(l).unwrap_or_default(),
        None => Value::Object(Default::default()),
    };
    let method = if login.is_some() {
        "helper.set_login"
    } else {
        "helper.clear_login"
    };
    if let Err(e) = bridge.call(method, params, CALL_TIMEOUT).await {
        log::warn!("Luca girişi yardımcıya verilemedi: {}", e.code);
    }
}

/// Kayıtlı Luca girişi var mı (şifre dönmez, kasa okunmaz).
#[tauri::command]
fn luca_login_status(creds: State<'_, Arc<Credentials>>) -> LucaLoginStatus {
    creds.luca_status()
}

/// Luca girişini bu bilgisayarın şifre kasasına yazar ve yardımcıya verir.
/// Hata metinleri hiçbir giriş değerini içermez.
#[tauri::command]
async fn luca_login_save(
    state: State<'_, SidecarState>,
    creds: State<'_, Arc<Credentials>>,
    customer: String,
    user: String,
    password: String,
) -> Result<LucaLoginStatus, RpcError> {
    let login = LucaLogin {
        customer: customer.trim().to_string(),
        user: user.trim().to_string(),
        password,
        rejected: false,
    };
    if login.user.is_empty() || login.password.is_empty() {
        return Err(RpcError::new(
            "LOGIN_FIELDS_NEEDED",
            "Kullanıcı adı ve şifre gerekli.",
        ));
    }
    if login.customer.len() > 64 || login.user.len() > 128 || login.password.len() > 256 {
        return Err(RpcError::new("LOGIN_TOO_LONG", "Giriş bilgisi çok uzun."));
    }
    let status = creds.luca_save(&login)?;
    if let Ok(bridge) = current_bridge(&state) {
        push_luca_login(bridge, Some(login)).await;
    }
    Ok(status)
}

/// "Kayıtlı girişi sil" / "her seferinde kendim gireyim".
#[tauri::command]
async fn luca_login_delete(
    state: State<'_, SidecarState>,
    creds: State<'_, Arc<Credentials>>,
) -> Result<LucaLoginStatus, RpcError> {
    creds.luca_delete()?;
    if let Ok(bridge) = current_bridge(&state) {
        push_luca_login(bridge, None).await;
    }
    Ok(LucaLoginStatus::default())
}

fn current_bridge(state: &SidecarState) -> Result<Arc<Bridge>, RpcError> {
    state
        .bridge
        .read()
        .unwrap()
        .clone()
        .filter(|b| b.is_alive())
        .ok_or_else(|| RpcError::new("SIDECAR_DOWN", "sidecar çalışmıyor"))
}

#[tauri::command]
async fn sidecar_call(
    state: State<'_, SidecarState>,
    method: String,
    params: Option<Value>,
) -> Result<Value, RpcError> {
    if !ALLOWED_METHODS.contains(&method.as_str()) {
        return Err(RpcError::new(
            "FORBIDDEN_METHOD",
            format!("izin verilmeyen yöntem: {method}"),
        ));
    }
    let bridge = current_bridge(&state)?;
    bridge
        .call(
            &method,
            params.unwrap_or(Value::Object(Default::default())),
            CALL_TIMEOUT,
        )
        .await
}

#[derive(serde::Serialize)]
struct SidecarStatus {
    alive: bool,
    ready: Option<Value>,
    /// Üst üste başlatılamadı ya da art arda kapandı (denetim O1, O2).
    problem: Option<supervisor::Problem>,
}

#[tauri::command]
fn sidecar_status(state: State<'_, SidecarState>) -> SidecarStatus {
    SidecarStatus {
        alive: current_bridge(&state).is_ok(),
        ready: state.ready.lock().unwrap().clone(),
        problem: state.health.lock().unwrap().problem(),
    }
}

#[tauri::command]
fn sidecar_restart(app: AppHandle) -> Result<(), String> {
    set_paused(&app, false)
}

/// İşletim sisteminin klasör seçicisi (#206): kullanıcı yol yazmaz. İptal
/// edilirse `None`. Diyalog yalnızca kabuktan açılır; ön yüze dosya sistemi
/// izni verilmez.
#[tauri::command]
async fn pick_folder(app: AppHandle) -> Result<Option<String>, RpcError> {
    use tauri_plugin_dialog::DialogExt;
    let (tx, rx) = tokio::sync::oneshot::channel();
    let mut dialog = app
        .dialog()
        .file()
        .set_title(texts::say("dialog.watch_folder"));
    if let Some(w) = app.get_webview_window(MAIN_WINDOW) {
        dialog = dialog.set_parent(&w);
    }
    dialog.pick_folder(move |p| {
        let _ = tx.send(p);
    });
    let picked = rx
        .await
        .map_err(|_| RpcError::new("DIALOG_CLOSED", "Klasör seçici kapandı."))?;
    Ok(picked
        .and_then(|p| p.into_path().ok())
        .map(|p| p.to_string_lossy().into_owned()))
}

/// "Luca / SGK ekranlarını tanıt" raporunu kullanıcının seçtiği dosyaya
/// yazar. Kayıt yeri işletim sisteminin kaydetme penceresinden seçilir; ön
/// yüze dosya sistemi izni verilmez. `site` yalnızca önerilen dosya adını ve
/// pencere başlığını seçer (rapor yardımcıdaki açık keşiften gelir). İptal
/// edilirse `None`.
#[tauri::command]
async fn luca_screens_save(
    app: AppHandle,
    state: State<'_, SidecarState>,
    site: Option<String>,
) -> Result<Option<String>, RpcError> {
    let (title, file_name) = if site.as_deref() == Some("sgk") {
        (texts::say("dialog.save_sgk"), "sgk-ekranlar.json")
    } else {
        (texts::say("dialog.save_luca"), "luca-ekranlar.json")
    };
    use tauri_plugin_dialog::DialogExt;
    let bridge = current_bridge(&state)?;
    let res = bridge
        .call(
            "helper.discovery_export",
            Value::Object(Default::default()),
            CALL_TIMEOUT,
        )
        .await?;
    let json = res
        .get("json")
        .and_then(Value::as_str)
        .ok_or_else(|| RpcError::new("DISCOVERY_FAILED", "Ekran raporu hazırlanamadı."))?
        .to_string();
    let (tx, rx) = tokio::sync::oneshot::channel();
    let mut dialog = app
        .dialog()
        .file()
        .set_title(title)
        .set_file_name(file_name)
        .add_filter("JSON", &["json"]);
    if let Some(w) = app.get_webview_window(MAIN_WINDOW) {
        dialog = dialog.set_parent(&w);
    }
    dialog.save_file(move |p| {
        let _ = tx.send(p);
    });
    let picked = rx
        .await
        .map_err(|_| RpcError::new("DIALOG_CLOSED", "Kaydetme penceresi kapandı."))?;
    let Some(path) = picked.and_then(|p| p.into_path().ok()) else {
        return Ok(None);
    };
    std::fs::write(&path, json.as_bytes()).map_err(|e| {
        log::error!("ekran raporu yazılamadı: {e}");
        RpcError::new("FILE_NOT_SAVED", "Ekran raporu dosyaya yazılamadı.")
    })?;
    Ok(Some(path.to_string_lossy().into_owned()))
}

#[derive(serde::Serialize)]
struct ShellSettings {
    autostart: bool,
    paused: bool,
}

/// Arayüzün dili: tepsi menüsü, sistem pencereleri ve kabuğun bildirimleri.
#[tauri::command]
fn set_language(app: AppHandle, language: String) {
    if texts::set_language(&language) {
        tray::refresh(&app);
    }
}

/// Sistem bildirimi (denetim Y2). Ön yüz web `Notification` API'sini
/// kullanıyordu; bu, bildirim eklentisinin komutlarına gider ve ana pencerenin
/// yeteneklerinde `notification:*` izni olmadığı için sessizce reddediliyordu.
/// Bildirim artık kabuktan gösterilir (ofis paneli bildirimiyle aynı yol).
/// Metinler kısaltılır; yalnızca ana pencere çağırabilir.
#[tauri::command]
fn notify(app: AppHandle, title: String, body: String) -> Result<(), RpcError> {
    use tauri_plugin_notification::NotificationExt;
    let title = clip_text(&title, 120);
    if title.is_empty() {
        return Err(RpcError::new("NOTICE_FAILED", "Bildirim başlığı boş."));
    }
    app.notification()
        .builder()
        .title(title)
        .body(clip_text(&body, 400))
        .show()
        .map_err(|e| {
            log::warn!("bildirim gösterilemedi: {e}");
            RpcError::new("NOTICE_FAILED", "Bildirim gösterilemedi.")
        })
}

/// Metni boşlukları sadeleştirip en çok `max` karaktere kısaltır.
fn clip_text(s: &str, max: usize) -> String {
    let flat = s.split_whitespace().collect::<Vec<_>>().join(" ");
    if flat.chars().count() <= max {
        return flat;
    }
    let mut out: String = flat.chars().take(max.saturating_sub(1)).collect();
    out.push('…');
    out
}

/// Arka plan ayarları (#204): otomatik başlatma ve izleme durumu.
#[tauri::command]
fn shell_settings(app: AppHandle) -> ShellSettings {
    ShellSettings {
        autostart: app.autolaunch().is_enabled().unwrap_or(false),
        paused: is_paused(&app),
    }
}

#[tauri::command]
fn set_autostart_enabled(app: AppHandle, enabled: bool) -> Result<bool, String> {
    set_autostart(&app, enabled)?;
    app.autolaunch().is_enabled().map_err(|e| e.to_string())
}

#[tauri::command]
fn set_watch_paused(app: AppHandle, paused: bool) -> Result<bool, String> {
    set_paused(&app, paused)?;
    Ok(is_paused(&app))
}

fn update_settings_dir(app: &AppHandle) -> Option<std::path::PathBuf> {
    app.path().app_config_dir().ok()
}

/// Durumu değiştirir ve ön yüze `updater://status` olarak bildirir.
fn set_update_status(app: &AppHandle, f: impl FnOnce(&mut updater::Status)) -> updater::Status {
    let state = app.state::<UpdaterState>();
    let snapshot = {
        let mut st = state.status.lock().unwrap();
        f(&mut st);
        st.clone()
    };
    let _ = app.emit("updater://status", &snapshot);
    if let Ok(v) = serde_json::to_value(&snapshot) {
        tray::on_update_status(app, &v);
    }
    snapshot
}

/// Seçili kanalın manifestini denetler. Kapalıysa ağa çıkmaz.
async fn run_update_check(app: &AppHandle) -> updater::Status {
    let state = app.state::<UpdaterState>();
    let Ok(cfg) = state.cfg.clone() else {
        return state.status.lock().unwrap().clone();
    };
    if state.installing.load(Ordering::SeqCst) {
        return state.status.lock().unwrap().clone();
    }
    let channel = state.status.lock().unwrap().channel;
    set_update_status(app, |s| {
        s.state = "checking";
        s.error = None;
        s.error_code = None;
    });
    let result = match updater::updater_for(app, &cfg, channel, None) {
        Ok(u) => u.check().await.map_err(|e| e.to_string()),
        Err(e) => Err(e),
    };
    let now = chrono_now();
    match result {
        Ok(Some(u)) => {
            log::info!("güncelleme var: {} ({})", u.version, channel.as_str());
            set_update_status(app, |s| {
                s.state = "available";
                s.available = Some(u.version.clone());
                s.notes = u.body.clone();
                s.checked_at = Some(now);
            })
        }
        Ok(None) => set_update_status(app, |s| {
            s.state = "up_to_date";
            s.available = None;
            s.notes = None;
            s.checked_at = Some(now);
        }),
        Err(e) => {
            log::warn!("güncelleme denetlenemedi: {e}");
            set_update_status(app, |s| {
                s.state = "error";
                let e = updater::user_error(&e);
                s.error = Some(e.message);
                s.error_code = Some(e.code);
            })
        }
    }
}

/// Açılıştan kısa süre sonra ve 6 saatte bir denetler (#205).
fn spawn_update_loop(app: AppHandle) {
    tauri::async_runtime::spawn(async move {
        tokio::time::sleep(updater::FIRST_CHECK_DELAY).await;
        loop {
            run_update_check(&app).await;
            tokio::time::sleep(updater::CHECK_INTERVAL).await;
        }
    });
}

/// Güncel durum (ağa çıkmaz).
#[tauri::command]
fn update_status(state: State<'_, UpdaterState>) -> updater::Status {
    state.status.lock().unwrap().clone()
}

/// Şimdi denetle.
#[tauri::command]
async fn update_check(app: AppHandle) -> Result<updater::Status, RpcError> {
    Ok(run_update_check(&app).await)
}

/// Kanalı (stable / beta) değiştirir, kaydeder ve yeniden denetler.
#[tauri::command]
async fn update_set_channel(app: AppHandle, channel: String) -> Result<updater::Status, RpcError> {
    let ch = updater::Channel::parse(&channel)
        .ok_or_else(|| RpcError::new("SETTING_NOT_SAVED", "Bilinmeyen güncelleme kanalı."))?;
    if let Some(dir) = update_settings_dir(&app) {
        if let Err(e) = updater::save_channel(&dir, ch) {
            log::error!("güncelleme kanalı kaydedilemedi: {e}");
            return Err(RpcError::new(
                "SETTING_NOT_SAVED",
                "Kanal seçimi kaydedilemedi.",
            ));
        }
    }
    set_update_status(&app, |s| {
        s.channel = ch;
        s.available = None;
        s.notes = None;
    });
    Ok(run_update_check(&app).await)
}

/// Gece kurulumunu (denetim O11) açar ya da kapatır ve kaydeder.
#[tauri::command]
fn update_set_night_install(app: AppHandle, enabled: bool) -> Result<updater::Status, RpcError> {
    if let Some(dir) = update_settings_dir(&app) {
        if let Err(e) = updater::save_night_install(&dir, enabled) {
            log::error!("gece kurulumu ayarı kaydedilemedi: {e}");
            return Err(RpcError::new("SETTING_NOT_SAVED", "Ayar kaydedilemedi."));
        }
    }
    Ok(set_update_status(&app, |s| s.night_install = enabled))
}

/// Gece kurulumu (denetim O11): tepside çalışan aktarıcı bilgisayar pencere
/// açılmadan da güncellenir. Ayar açıksa, güncelleme hazırsa, yerel saat gece
/// aralığındaysa ve yardımcı o an görev yürütmüyorsa kurulur.
fn spawn_night_install_loop(app: AppHandle) {
    tauri::async_runtime::spawn(async move {
        loop {
            tokio::time::sleep(updater::NIGHT_CHECK_INTERVAL).await;
            let (enabled, state) = {
                let st = app.state::<UpdaterState>();
                let s = st.status.lock().unwrap();
                (s.night_install, s.state)
            };
            if !updater::night_install_due(enabled, state, tray::local_hour()) {
                continue;
            }
            if helper_busy(&app).await {
                log::info!("gece kurulumu ertelendi: yardımcı görev yürütüyor");
                continue;
            }
            log::info!("gece kurulumu başlıyor");
            if let Err(e) = update_install(app.clone()).await {
                log::warn!("gece kurulumu yapılamadı: {e}");
            }
        }
    });
}

/// Luca ya da SGK yardımcısı şu an görev yürütüyor mu? Sidecar yanıt
/// vermezse meşgul sayılır; kurulum sonraki denemeye kalır.
async fn helper_busy(app: &AppHandle) -> bool {
    let Ok(bridge) = current_bridge(&app.state::<SidecarState>()) else {
        return true;
    };
    for method in ["helper.status", "helper.sgk_status"] {
        let params = Value::Object(Default::default());
        match bridge.call(method, params, CALL_TIMEOUT).await {
            Ok(v) if !updater::task_running(&v) => {}
            _ => return true,
        }
    }
    false
}

/// Güncellemeyi indirir (ilerleme `updater://progress`), kurar ve uygulamayı
/// yeniden başlatır. Güncelleme yoksa hiçbir şey yapmaz.
#[tauri::command]
async fn update_install(app: AppHandle) -> Result<(), RpcError> {
    let state = app.state::<UpdaterState>();
    let Ok(cfg) = state.cfg.clone() else {
        return Err(RpcError::new(
            "UPDATE_OFF",
            "Bu derlemede otomatik güncelleme kapalı.",
        ));
    };
    // Kurulum uygulamayı yeniden başlatır; Luca ya da SGK'da yürüyen bir işi
    // yarıda kesmemek için gece kurulumu gibi elle kurulum da bekler (#1032).
    if helper_busy(&app).await {
        return Err(RpcError::new(
            "UPDATE_HELPER_BUSY",
            "Yardımcı şu an bir iş yürütüyor; iş bitince güncelleyin.",
        ));
    }
    if state.installing.swap(true, Ordering::SeqCst) {
        return Err(RpcError::new(
            "UPDATE_BUSY",
            "Güncelleme zaten indiriliyor.",
        ));
    }
    let channel = state.status.lock().unwrap().channel;
    let result = install_update(&app, &cfg, channel).await;
    state.installing.store(false, Ordering::SeqCst);
    match result {
        Ok(true) => {
            log::info!("güncelleme kuruldu, yeniden başlatılıyor");
            stop_sidecar(&app, Mode::ShuttingDown);
            app.restart();
        }
        Ok(false) => {
            set_update_status(&app, |s| {
                s.state = "up_to_date";
                s.available = None;
            });
            Ok(())
        }
        Err(e) => {
            log::error!("güncelleme kurulamadı: {e}");
            let shown = updater::user_error(&e);
            set_update_status(&app, |s| {
                s.state = "error";
                s.error = Some(shown.message.clone());
                s.error_code = Some(shown.code.clone());
            });
            Err(shown)
        }
    }
}

async fn install_update(
    app: &AppHandle,
    cfg: &updater::Config,
    channel: updater::Channel,
) -> Result<bool, String> {
    // Denetim D2-1: Windows'ta güncelleyici kurucuyu başlatıp süreci hemen
    // kapatır; `update_install`'daki `stop_sidecar` satırına hiç gelinmez.
    // Sidecar açık kalırsa kurucu `hakan-sidecar.exe`'yi yazamaz ("dosya
    // yazılamadı" penceresi, yarım kurulum). Kurucu başlamadan sidecar
    // durdurulur ve kapanması için kısa süre beklenir.
    let exit_app = app.clone();
    let before_exit = move || {
        log::info!("güncelleme kurucusu başlıyor: arka plan hizmeti durduruluyor");
        stop_sidecar(&exit_app, Mode::ShuttingDown);
        std::thread::sleep(SIDECAR_EXIT_WAIT);
    };
    let u = updater::updater_with_exit_hook(app, cfg, channel, None, Some(before_exit))?;
    let Some(update) = u.check().await.map_err(|e| e.to_string())? else {
        return Ok(false);
    };
    set_update_status(app, |s| {
        s.state = "downloading";
        s.available = Some(update.version.clone());
        s.error = None;
        s.error_code = None;
    });
    let mut progress = updater::Progress::default();
    let progress_app = app.clone();
    let done_app = app.clone();
    update
        .download_and_install(
            move |chunk, total| {
                progress.add(chunk, total);
                let _ = progress_app.emit("updater://progress", progress);
            },
            move || {
                set_update_status(&done_app, |s| s.state = "installing");
            },
        )
        .await
        .map_err(|e| e.to_string())?;
    Ok(true)
}

/// `--self-test`: uygulama açılır, sidecar'a ping atar, sonucu stdout'a tek
/// satır JSON olarak yazar ve çıkar (0 başarı, 1 hata). Sürüm iş akışı imzalı
/// paketi bununla dener: "açılıyor ve sidecar ile konuşuyor" (#50).
fn self_test(app: AppHandle) {
    tauri::async_runtime::spawn(async move {
        let started = std::time::Instant::now();
        let mut result = Err(RpcError::new("SIDECAR_DOWN", "sidecar başlamadı"));
        while started.elapsed() < Duration::from_secs(20) {
            let bridge = current_bridge(&app.state::<SidecarState>());
            if let Ok(b) = bridge {
                result = b
                    .call(
                        "version",
                        Value::Object(Default::default()),
                        Duration::from_secs(5),
                    )
                    .await;
                if result.is_ok() {
                    break;
                }
            }
            tokio::time::sleep(Duration::from_millis(200)).await;
        }
        let line = match &result {
            Ok(v) => serde_json::json!({
                "ok": true,
                "app_version": app.package_info().version.to_string(),
                "sidecar": v,
                "elapsed_ms": started.elapsed().as_millis() as u64,
            }),
            Err(e) => serde_json::json!({ "ok": false, "error": e }),
        };
        println!("{line}");
        app.exit(if result.is_ok() { 0 } else { 1 });
    });
}

/// Kalıcı günlük (#204): uygulamanın günlük klasörüne, dönerek (5 × 2 MB)
/// ve maskelenerek (`logmask`) yazılır; geliştirmede stdout'a da gider.
fn log_plugin() -> tauri::plugin::TauriPlugin<tauri::Wry> {
    use tauri_plugin_log::{RotationStrategy, Target, TargetKind};
    tauri_plugin_log::Builder::new()
        .targets([
            Target::new(TargetKind::LogDir {
                file_name: Some("hakan".into()),
            }),
            Target::new(TargetKind::Stdout),
        ])
        .level(log::LevelFilter::Info)
        .max_file_size(2 * 1024 * 1024)
        .rotation_strategy(RotationStrategy::KeepSome(5))
        .format(|out, message, record| {
            out.finish(format_args!(
                "{} {} {} {}",
                chrono_now(),
                record.level(),
                record.target(),
                logmask::mask(&message.to_string())
            ))
        })
        .build()
}

/// Günlük satırı için UTC zaman damgası (RFC 3339).
fn chrono_now() -> String {
    time::OffsetDateTime::now_utc()
        .format(&time::format_description::well_known::Rfc3339)
        .unwrap_or_default()
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    // Yerel saat dilimi iş parçacıkları açılmadan okunur (tepsi sayaçları).
    tray::init_local_offset();
    let background = std::env::args().any(|a| a == BACKGROUND_ARG);
    let self_test_mode = std::env::args().any(|a| a == "--self-test");

    let app = tauri::Builder::default()
        // Tek örnek: ikinci açılış yeni süreç başlatmaz, açık pencereyi öne getirir.
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            show_main(app);
        }))
        .plugin(log_plugin())
        .plugin(tauri_plugin_shell::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_process::init())
        .plugin(tauri_plugin_autostart::init(
            MacosLauncher::LaunchAgent,
            Some(vec![BACKGROUND_ARG]),
        ))
        .manage(SidecarState::default())
        .manage(guide::Layout::default())
        .setup(move |app| {
            // Güncelleyici (#205): anahtar ve adres derleme zamanında gelir.
            let cfg = updater::Config::from_build();
            let version = app.package_info().version.to_string();
            let channel = app
                .path()
                .app_config_dir()
                .map(|d| updater::load_channel(&d, &version))
                .unwrap_or_else(|_| updater::Channel::default_for(&version));
            if let Err(d) = &cfg {
                log::info!("güncelleyici kapalı: {d:?}");
            }
            let mut status = updater::Status::initial(version, channel, &cfg);
            status.night_install = app
                .path()
                .app_config_dir()
                .map(|d| updater::load_night_install(&d))
                .unwrap_or(false);
            let enabled = cfg.is_ok();
            if let Ok(c) = &cfg {
                app.handle().plugin(
                    tauri_plugin_updater::Builder::new()
                        .pubkey(c.pubkey.clone())
                        .build(),
                )?;
            }
            app.manage(UpdaterState {
                cfg,
                status: Mutex::new(status),
                installing: AtomicBool::new(false),
            });
            office::init(app.handle());
            // Kayıtlı girişler: sidecar'dan önce, şifre kasasına dokunmadan.
            let data_dir = app.path().app_data_dir()?;
            app.manage(Arc::new(Credentials::open(
                &data_dir,
                Box::new(secrets::OsVault),
            )));
            if let Err(e) = start_sidecar(app.handle()) {
                // Denetim O1: ilk başlatma da geri çekilmeli olarak yeniden
                // denenir; üst üste başarısızlıkta arayüz nedeni gösterir.
                log::error!("sidecar başlatılamadı: {e}");
                note_start_error(app.handle(), &e);
                let state = app.state::<SidecarState>();
                let generation = state.generation.load(Ordering::SeqCst);
                schedule_restart(app.handle(), generation);
            }
            if self_test_mode {
                self_test(app.handle().clone());
                return Ok(());
            }
            apply_default_autostart(app.handle());
            if enabled {
                spawn_update_loop(app.handle().clone());
                spawn_night_install_loop(app.handle().clone());
            }
            // Tepsi yoksa (ör. masaüstü ortamı desteklemiyor) pencere kapanınca
            // uygulama görünmez kalmasın diye gizleme yerine çıkış yapılır.
            let tray_ok = match tray::build(app.handle()) {
                Ok(()) => true,
                Err(e) => {
                    log::error!("tepsi simgesi kurulamadı: {e}");
                    false
                }
            };
            app.manage(TrayReady(tray_ok));
            if background {
                if let Some(w) = app.get_webview_window(MAIN_WINDOW) {
                    let _ = w.hide();
                }
            }
            Ok(())
        })
        .on_window_event(|window, event| {
            // Ana pencere kapanınca uygulama tepside kalır; sidecar ve klasör
            // izleme sürer (#204). Çıkış tepsi menüsünden. Ofis paneli
            // penceresi gerçekten kapanır (oturum çerezi profilde kalır).
            if let WindowEvent::ThemeChanged(_) = event {
                // Tepsi simgesi açık/koyu temaya göre yeniden çizilir.
                tray::refresh(window.app_handle());
            }
            if let WindowEvent::CloseRequested { api, .. } = event {
                let tray = window
                    .try_state::<TrayReady>()
                    .map(|t| t.0)
                    .unwrap_or(false);
                if tray && window.label() == MAIN_WINDOW {
                    api.prevent_close();
                    let _ = window.hide();
                }
            }
        })
        .invoke_handler(main_window_only(tauri::generate_handler![
            sidecar_call,
            sidecar_status,
            sidecar_restart,
            shell_settings,
            set_autostart_enabled,
            permissions::permission_states,
            permissions::permission_request_notifications,
            permissions::permission_open,
            set_watch_paused,
            set_language,
            notify,
            pick_folder,
            luca_screens_save,
            update_status,
            update_check,
            update_set_channel,
            update_set_night_install,
            update_install,
            luca_login_status,
            luca_login_save,
            luca_login_delete,
            sgk::sgk_logins_list,
            sgk::sgk_login_save,
            sgk::sgk_login_delete,
            office::office_status,
            office::office_open,
            office::office_reload,
            office::office_pick_download_dir,
            office::office_clear_download_dir,
            guide::guide_layout,
        ]))
        .build(tauri::generate_context!())
        .expect("HAKAN masaüstü başlatılamadı");

    app.run(|app, event| match event {
        // Hangi yoldan çıkılırsa çıkılsın sidecar arkada kalmaz.
        RunEvent::Exit => stop_sidecar(app, Mode::ShuttingDown),
        // macOS: pencere kapatılıp tepside kalan uygulama Dock'tan, Launchpad'den
        // ya da Finder'dan yeniden açılınca yeni süreç başlamaz (tek örnek
        // eklentisi tetiklenmez); pencere burada gösterilir (denetim Y1).
        #[cfg(target_os = "macos")]
        RunEvent::Reopen { .. } => show_main(app),
        _ => {}
    });
}

/// Tepsi simgesi kuruldu mu? Kurulamadıysa pencere kapanınca çıkılır.
struct TrayReady(bool);

#[cfg(test)]
mod tests {
    use super::{clip_text, load_autostart_choice, save_autostart_choice};

    #[test]
    fn autostart_choice_persists() {
        let dir = std::env::temp_dir().join(format!("hakan-autostart-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        assert_eq!(
            load_autostart_choice(&dir),
            None,
            "seçim yoksa varsayılan uygulanır"
        );
        save_autostart_choice(&dir, false).unwrap();
        assert_eq!(load_autostart_choice(&dir), Some(false), "kapatma kalıcı");
        save_autostart_choice(&dir, true).unwrap();
        assert_eq!(load_autostart_choice(&dir), Some(true));
        std::fs::write(dir.join(super::AUTOSTART_FILE), b"{bozuk").unwrap();
        assert_eq!(load_autostart_choice(&dir), None);
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn clip_text_flattens_and_clips() {
        assert_eq!(
            clip_text("  Luca\n yardımcısı   bekliyor ", 120),
            "Luca yardımcısı bekliyor"
        );
        let long = "ç".repeat(130);
        let out = clip_text(&long, 120);
        assert_eq!(out.chars().count(), 120);
        assert!(out.ends_with('…'));
        assert_eq!(clip_text("   ", 10), "");
    }
}
