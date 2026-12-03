//! Kayıtlı girişler (#1033). Kural: kullanıcı Luca ya da SGK girişi
//! kaydetmedikçe OS şifre kasasına HİÇ gidilmez (okuma, yazma, silme, "var
//! mı" sorgusu dahil).
//!
//! - "Kayıtlı mı", "reddedildi mi" ve SGK işyeri listesi `credentials.json`
//!   dosyasındadır; şifre ve tam kullanıcı adı içermez.
//! - HAKAN oturumu `session.rs` dosyasındadır, kasada değil.
//! - Eski sürümden gelen kayıtlar bir kez taşınır. Yeni kurulumda taşıma
//!   adımı çalışmaz; eski kurulum, sidecar'ın `agent-state.json` dosyasındaki
//!   giriş izinden anlaşılır.
//! - Kullanıcı kasa iznini reddederse o çalışmada yeniden sorulmaz.

use crate::bridge::RpcError;
use std::path::{Path, PathBuf};
use std::sync::{Mutex, MutexGuard};

use serde::{Deserialize, Serialize};

use crate::secrets::{Vault, LEGACY_REFRESH_KEY, LEGACY_SGK_INDEX_KEY, LUCA_LOGIN_KEY};
use crate::session::{write_private, SessionFile};
use crate::sgk::{login_key, SgkIndexItem, SgkSecret};

const INDEX_FILE: &str = "credentials.json";
/// Sidecar'ın durum dosyası (`desktop/sidecar/agent/state.go`).
const AGENT_STATE_FILE: &str = "agent-state.json";
/// Kasa izin vermezse taşıma en çok bu kadar açılışta denenir.
const MAX_MIGRATION_TRIES: u8 = 2;

/// Kasadan okunamayan girişin nedeni (ön yüze giden kod).
#[derive(Serialize, Clone, Copy, Debug, PartialEq, Eq)]
#[serde(rename_all = "snake_case")]
pub enum Problem {
    /// İzin verilmedi ya da kasa kilitli.
    Denied,
    /// Kayıt kasadan silinmiş; yeniden kaydedilmeli.
    Missing,
}

#[derive(Serialize, Deserialize)]
pub struct LucaLogin {
    #[serde(default)]
    pub customer: String,
    pub user: String,
    pub password: String,
    /// Luca bu bilgiyi reddetti (denetim O7): yeniden kaydedilene kadar
    /// yardımcı otomatik giriş denemez (hesap kilitlenmesin).
    #[serde(default)]
    pub rejected: bool,
}

/// Ön yüze dönen kayıtlı Luca girişi durumu: şifre yok, değerler kısaltılmış.
#[derive(Serialize, Default, Debug, PartialEq)]
pub struct LucaLoginStatus {
    pub saved: bool,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub customer: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub user: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub problem: Option<Problem>,
}

#[derive(Serialize, Deserialize, Clone, Default)]
struct LucaMark {
    customer: String,
    user: String,
    #[serde(default)]
    rejected: bool,
}

impl LucaMark {
    fn of(l: &LucaLogin) -> Self {
        Self {
            customer: shorten(&l.customer),
            user: shorten(&l.user),
            rejected: l.rejected,
        }
    }
}

#[derive(Serialize, Deserialize, Clone, Default)]
struct Index {
    #[serde(default)]
    luca: Option<LucaMark>,
    #[serde(default)]
    sgk: Vec<SgkIndexItem>,
    /// Eski sürümden taşınmayı bekleyen kasa anahtarları.
    #[serde(default)]
    pending: Vec<String>,
    #[serde(default)]
    tries: u8,
}

pub struct Credentials {
    path: PathBuf,
    vault: Box<dyn Vault>,
    session: SessionFile,
    index: Mutex<Index>,
    /// Aynı anda tek taşıma (sidecar yeniden başlarsa ikincisi bekler).
    migrating: Mutex<()>,
    luca_problem: Mutex<Option<Problem>>,
    sgk_denied: Mutex<bool>,
}

fn lock<T>(m: &Mutex<T>) -> MutexGuard<'_, T> {
    m.lock().unwrap_or_else(|e| e.into_inner())
}

/// Hesabı tanımaya yetecek kadarı: ilk iki karakter.
fn shorten(s: &str) -> String {
    if s.is_empty() {
        return String::new();
    }
    let head: String = s.chars().take(2).collect();
    format!("{head}•••")
}

/// Bu bilgisayarda daha önce HAKAN'a giriş yapılmış mı? Yeni kurulumda dosya
/// yoktur ya da sunucu adresi boştur.
fn used_before(dir: &Path) -> bool {
    #[derive(Deserialize)]
    struct AgentState {
        #[serde(default)]
        base_url: String,
    }
    std::fs::read(dir.join(AGENT_STATE_FILE))
        .ok()
        .and_then(|raw| serde_json::from_slice::<AgentState>(&raw).ok())
        .is_some_and(|s| !s.base_url.is_empty())
}

impl Credentials {
    /// Kasaya dokunmaz. Sidecar'dan ÖNCE çağrılır: eski kurulum izi,
    /// kullanıcı bu sürümde ilk kez giriş yapmadan okunmalı.
    pub fn open(dir: &Path, vault: Box<dyn Vault>) -> Self {
        let path = dir.join(INDEX_FILE);
        let stored = std::fs::read(&path)
            .ok()
            .and_then(|raw| serde_json::from_slice::<Index>(&raw).ok());
        let fresh = stored.is_none();
        let index = stored.unwrap_or_else(|| Index {
            pending: if used_before(dir) {
                [LEGACY_REFRESH_KEY, LUCA_LOGIN_KEY, LEGACY_SGK_INDEX_KEY]
                    .map(String::from)
                    .to_vec()
            } else {
                Vec::new()
            },
            ..Index::default()
        });
        let c = Self {
            path,
            vault,
            session: SessionFile::new(dir),
            index: Mutex::new(index),
            migrating: Mutex::new(()),
            luca_problem: Mutex::new(None),
            sgk_denied: Mutex::new(false),
        };
        if fresh {
            if let Err(e) = c.update(|_| {}) {
                log::warn!("{e}");
            }
        }
        c
    }

    /// Dizini değiştirir; diske yazılamazsa bellekteki de değişmez.
    fn update(&self, f: impl FnOnce(&mut Index)) -> Result<(), String> {
        let mut guard = lock(&self.index);
        let mut next = guard.clone();
        f(&mut next);
        let raw = serde_json::to_vec_pretty(&next).map_err(|e| e.to_string())?;
        write_private(&self.path, &raw)
            .map_err(|e| format!("kayıtlı girişler dosyası yazılamadı: {}", e.kind()))?;
        *guard = next;
        Ok(())
    }

    // --- HAKAN oturumu ---

    pub fn session_store(&self, token: &str) {
        if let Err(e) = self.session.store(token) {
            log::error!("oturum dosyası yazılamadı: {}", e.kind());
        }
    }

    pub fn session_clear(&self) {
        if let Err(e) = self.session.clear() {
            log::error!("oturum dosyası silinemedi: {}", e.kind());
        }
    }

    /// Sürdürülecek oturum. Eski kayıtlar varsa önce taşınır; bu sırada sistem
    /// izin penceresi açabilir, çağıran iş parçacığı bekler.
    pub fn session_to_resume(&self) -> Option<String> {
        let had_file = self.session.exists();
        let moved = self.migrate();
        // Taşıma beklerken kullanıcı yeniden giriş yaptıysa o oturum zaten
        // açıktır; belirteç ikinci kez kullanılmaz.
        if !had_file && !moved {
            return None;
        }
        self.session.load()
    }

    /// Eski sürümün kasadaki kayıtlarını bir kez taşır. Oturum taşındıysa
    /// `true`.
    fn migrate(&self) -> bool {
        let _one = lock(&self.migrating);
        let pending = lock(&self.index).pending.clone();
        if pending.is_empty() {
            return false;
        }
        let mut moved_session = false;
        for key in pending {
            match self.migrate_key(&key) {
                Ok(moved) => {
                    moved_session |= moved;
                    if let Err(e) = self.update(|i| i.pending.retain(|k| *k != key)) {
                        log::warn!("{e}");
                    }
                }
                Err(e) => {
                    // İzin reddedildi: kalanlar için de pencere açılmaz.
                    log::warn!("eski kayıt taşınamadı ({key}): {e}");
                    let _ = self.update(|i| {
                        i.tries += 1;
                        if i.tries >= MAX_MIGRATION_TRIES {
                            i.pending.clear();
                        }
                    });
                    break;
                }
            }
        }
        moved_session
    }

    fn migrate_key(&self, key: &str) -> Result<bool, String> {
        let Some(raw) = self.vault.get(key)? else {
            return Ok(false);
        };
        match key {
            LEGACY_REFRESH_KEY => {
                let moved = !self.session.exists();
                if moved {
                    self.session.store(&raw).map_err(|e| e.to_string())?;
                }
                self.forget_legacy(key);
                Ok(moved)
            }
            LUCA_LOGIN_KEY => {
                // Şifre kasada kalır; yalnızca işareti dosyaya yazılır.
                if let Ok(l) = serde_json::from_str::<LucaLogin>(&raw) {
                    self.update(|i| {
                        i.luca.get_or_insert_with(|| LucaMark::of(&l));
                    })?;
                }
                Ok(false)
            }
            _ => {
                let old: Vec<SgkIndexItem> = serde_json::from_str(&raw).unwrap_or_default();
                self.update(|i| {
                    for it in old {
                        if !i.sgk.iter().any(|x| x.same_as(&it)) {
                            i.sgk.push(it);
                        }
                    }
                    i.sgk.sort_by_key(SgkIndexItem::order);
                })?;
                self.forget_legacy(key);
                Ok(false)
            }
        }
    }

    /// Değer artık dosyada; kasadaki eski kopya silinemezse yalnızca günlüğe.
    fn forget_legacy(&self, key: &str) {
        if let Err(e) = self.vault.delete(key) {
            log::warn!("eski kayıt kasadan silinemedi ({key}): {e}");
        }
    }

    // --- Luca girişi ---

    /// Kasayı okumaz.
    pub fn luca_status(&self) -> LucaLoginStatus {
        match &lock(&self.index).luca {
            Some(m) => LucaLoginStatus {
                saved: true,
                customer: m.customer.clone(),
                user: m.user.clone(),
                problem: *lock(&self.luca_problem),
            },
            None => LucaLoginStatus::default(),
        }
    }

    /// Yardımcıya verilecek giriş. Kayıt yoksa ya da bu çalışmada izin
    /// reddedildiyse kasaya gidilmez.
    pub fn luca_login(&self) -> Option<LucaLogin> {
        let mark = lock(&self.index).luca.clone()?;
        if lock(&self.luca_problem).is_some() {
            return None;
        }
        let problem = match self.vault.get(LUCA_LOGIN_KEY) {
            Ok(Some(raw)) => {
                if let Ok(mut l) = serde_json::from_str::<LucaLogin>(&raw) {
                    l.rejected = mark.rejected;
                    return Some(l);
                }
                Problem::Missing
            }
            Ok(None) => Problem::Missing,
            Err(e) => {
                log::warn!("kayıtlı Luca girişi okunamadı: {e}");
                Problem::Denied
            }
        };
        *lock(&self.luca_problem) = Some(problem);
        None
    }

    pub fn luca_save(&self, login: &LucaLogin) -> Result<LucaLoginStatus, RpcError> {
        let raw = serde_json::to_string(login)
            .map_err(|_| RpcError::new("LOGIN_NOT_SAVED", "Giriş bilgisi hazırlanamadı."))?;
        self.vault.set(LUCA_LOGIN_KEY, &raw).map_err(|e| {
            log::error!("Luca girişi şifre kasasına yazılamadı: {e}");
            RpcError::new("VAULT_DENIED", "Şifre kasası izin vermedi; giriş kaydedilmedi. İsterseniz “Her seferinde kendim gireyim” seçeneğini kullanın.")
        })?;
        self.update(|i| i.luca = Some(LucaMark::of(login)))
            .map_err(|e| {
                log::error!("{e}");
                RpcError::new("LOGIN_NOT_SAVED", "Luca girişi kaydedilemedi.")
            })?;
        *lock(&self.luca_problem) = None;
        Ok(self.luca_status())
    }

    pub fn luca_delete(&self) -> Result<(), RpcError> {
        if lock(&self.index).luca.is_none() {
            return Ok(());
        }
        self.vault.delete(LUCA_LOGIN_KEY).map_err(|e| {
            log::error!("kayıtlı Luca girişi silinemedi: {e}");
            RpcError::new("LOGIN_NOT_DELETED", "Kayıtlı Luca girişi silinemedi.")
        })?;
        self.update(|i| i.luca = None).map_err(|e| {
            log::error!("{e}");
            RpcError::new("LOGIN_NOT_DELETED", "Kayıtlı Luca girişi silinemedi.")
        })?;
        *lock(&self.luca_problem) = None;
        Ok(())
    }

    /// Luca bilgiyi reddetti: uygulama yeniden açılınca da denenmez.
    pub fn luca_mark_rejected(&self) {
        let res = self.update(|i| {
            if let Some(m) = &mut i.luca {
                m.rejected = true;
            }
        });
        if let Err(e) = res {
            log::error!("Luca ret işareti yazılamadı: {e}");
        }
    }

    // --- SGK girişleri ---

    /// Kayıtlı işyerleri (şifresiz). Kasayı okumaz.
    pub fn sgk_list(&self) -> Vec<SgkIndexItem> {
        lock(&self.index).sgk.clone()
    }

    /// Yardımcıya verilecek girişler. Kayıtlı işyeri yoksa ya da bu çalışmada
    /// izin reddedildiyse kasaya gidilmez.
    pub fn sgk_logins(&self) -> Vec<(SgkIndexItem, SgkSecret)> {
        let mut out = Vec::new();
        for it in self.sgk_list() {
            if *lock(&self.sgk_denied) {
                break;
            }
            match self
                .vault
                .get(&login_key(&it.engagement_uuid, &it.sicil_suffix))
            {
                Ok(Some(raw)) => {
                    if let Ok(s) = serde_json::from_str(&raw) {
                        out.push((it, s));
                    }
                }
                Ok(None) => log::warn!("SGK girişi kasada yok; yeniden kaydedilmeli"),
                Err(e) => {
                    log::warn!("SGK girişi okunamadı: {e}");
                    *lock(&self.sgk_denied) = true;
                }
            }
        }
        out
    }

    pub fn sgk_save(&self, item: SgkIndexItem, secret: &SgkSecret) -> Result<(), RpcError> {
        let raw = serde_json::to_string(secret)
            .map_err(|_| RpcError::new("LOGIN_NOT_SAVED", "Giriş bilgisi hazırlanamadı."))?;
        let key = login_key(&item.engagement_uuid, &item.sicil_suffix);
        self.vault.set(&key, &raw).map_err(|e| {
            log::error!("SGK girişi şifre kasasına yazılamadı: {e}");
            RpcError::new(
                "SGK_VAULT_DENIED",
                "Şifre kasası izin vermedi; SGK girişi kaydedilmedi.",
            )
        })?;
        self.update(|i| {
            i.sgk.retain(|x| !x.same_as(&item));
            i.sgk.push(item);
            i.sgk.sort_by_key(SgkIndexItem::order);
        })
        .map_err(|e| {
            log::error!("{e}");
            RpcError::new("LOGIN_NOT_SAVED", "SGK girişi kaydedilemedi.")
        })?;
        *lock(&self.sgk_denied) = false;
        Ok(())
    }

    /// Silinen kaydı döner; kayıtlı değilse kasaya gidilmez.
    pub fn sgk_delete(
        &self,
        engagement_uuid: &str,
        suffix: &str,
    ) -> Result<Option<SgkIndexItem>, RpcError> {
        let found = self
            .sgk_list()
            .into_iter()
            .find(|it| it.is(engagement_uuid, suffix));
        let Some(item) = found else {
            return Ok(None);
        };
        let failed = |e: String| {
            log::error!("SGK girişi silinemedi: {e}");
            RpcError::new("LOGIN_NOT_DELETED", "SGK girişi silinemedi.")
        };
        self.vault
            .delete(&login_key(engagement_uuid, suffix))
            .map_err(failed)?;
        self.update(|i| i.sgk.retain(|x| !x.same_as(&item)))
            .map_err(failed)?;
        Ok(Some(item))
    }

    /// Tek deneme kuralı uygulama yeniden açılınca da geçerli.
    pub fn sgk_mark_rejected(&self, engagement_uuid: &str, suffix: &str) {
        let res = self.update(|i| {
            for it in i.sgk.iter_mut().filter(|x| x.is(engagement_uuid, suffix)) {
                it.rejected = true;
            }
        });
        if let Err(e) = res {
            log::warn!("SGK girişi işareti yazılamadı: {e}");
        }
    }
}

#[cfg(test)]
pub(crate) mod tests {
    use std::collections::HashMap;
    use std::sync::atomic::{AtomicUsize, Ordering};
    use std::sync::Arc;

    use super::*;

    static SEQ: AtomicUsize = AtomicUsize::new(0);

    pub struct TempDir(PathBuf);

    impl TempDir {
        pub fn new(name: &str) -> Self {
            let n = SEQ.fetch_add(1, Ordering::SeqCst);
            let dir = std::env::temp_dir().join(format!("hakan-{name}-{}-{n}", std::process::id()));
            let _ = std::fs::remove_dir_all(&dir);
            std::fs::create_dir_all(&dir).unwrap();
            Self(dir)
        }

        pub fn path(&self) -> &Path {
            &self.0
        }
    }

    impl Drop for TempDir {
        fn drop(&mut self) {
            let _ = std::fs::remove_dir_all(&self.0);
        }
    }

    /// Her erişimi sayan sahte kasa.
    #[derive(Clone, Default)]
    struct FakeVault(Arc<Mutex<FakeState>>);

    #[derive(Default)]
    struct FakeState {
        items: HashMap<String, String>,
        calls: Vec<String>,
        deny: bool,
    }

    impl FakeVault {
        fn with(items: &[(&str, &str)]) -> Self {
            let v = Self::default();
            for (k, val) in items {
                lock(&v.0).items.insert(k.to_string(), val.to_string());
            }
            v
        }
        fn touch(&self, op: &str, key: &str) -> Result<MutexGuard<'_, FakeState>, String> {
            let mut s = lock(&self.0);
            s.calls.push(format!("{op} {key}"));
            if s.deny {
                return Err("kullanıcı izin vermedi".into());
            }
            Ok(s)
        }
        /// Son çağrıdan beri yapılan erişimler.
        fn calls(&self) -> Vec<String> {
            std::mem::take(&mut lock(&self.0).calls)
        }
        fn deny(&self, on: bool) {
            lock(&self.0).deny = on;
        }
        fn has(&self, key: &str) -> bool {
            lock(&self.0).items.contains_key(key)
        }
    }

    impl Vault for FakeVault {
        fn get(&self, key: &str) -> Result<Option<String>, String> {
            Ok(self.touch("get", key)?.items.get(key).cloned())
        }
        fn set(&self, key: &str, value: &str) -> Result<(), String> {
            self.touch("set", key)?
                .items
                .insert(key.into(), value.into());
            Ok(())
        }
        fn delete(&self, key: &str) -> Result<(), String> {
            self.touch("delete", key)?.items.remove(key);
            Ok(())
        }
    }

    const ENG: &str = "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f";
    const OLD_LUCA: &str =
        r#"{"customer":"12345","user":"ali.veli","password":"Gz-81","rejected":true}"#;

    fn open(dir: &TempDir, v: &FakeVault) -> Credentials {
        Credentials::open(dir.path(), Box::new(v.clone()))
    }

    fn used(dir: &TempDir) {
        let raw = r#"{"base_url":"https://api.example.test","machine_id":"hk-1","watches":[]}"#;
        std::fs::write(dir.path().join(AGENT_STATE_FILE), raw).unwrap();
    }

    fn luca() -> LucaLogin {
        LucaLogin {
            customer: "12345".into(),
            user: "ali.veli".into(),
            password: "Gz-81".into(),
            rejected: false,
        }
    }

    fn sgk_item() -> SgkIndexItem {
        SgkIndexItem {
            engagement_uuid: ENG.into(),
            taxpayer_title: "Zeytin Gıda".into(),
            sicil_suffix: "4821".into(),
            label: "Merkez".into(),
            workplace_uuid: "w1".into(),
            rejected: false,
        }
    }

    fn sgk_secret() -> SgkSecret {
        SgkSecret {
            user: "isveren".into(),
            system_password: "Sis-1".into(),
            workplace_password: "Isy-2".into(),
        }
    }

    /// Sidecar her hazır olduğunda kabuğun yaptığı.
    fn ready(c: &Credentials) -> (Option<String>, Option<LucaLogin>, usize) {
        let s = c.session_to_resume();
        (s, c.luca_login(), c.sgk_logins().len())
    }

    #[test]
    fn clean_install_never_touches_the_vault() {
        let dir = TempDir::new("clean");
        let v = FakeVault::default();
        // Önceki sürümden kalmamış, yalnızca sidecar'ın açılışta yazdığı dosya.
        std::fs::write(
            dir.path().join(AGENT_STATE_FILE),
            r#"{"base_url":"","machine_id":"hk-1"}"#,
        )
        .unwrap();
        let c = open(&dir, &v);
        assert!(ready(&c).0.is_none());
        // Giriş, belirteç yenileme, ayar ekranları, ret olayları, "kendim gireyim".
        c.session_store("t1");
        c.session_store("t2");
        used(&dir);
        assert_eq!(c.luca_status(), LucaLoginStatus::default());
        assert!(c.sgk_list().is_empty());
        c.luca_mark_rejected();
        c.sgk_mark_rejected(ENG, "4821");
        c.luca_delete().unwrap();
        assert!(c.sgk_delete(ENG, "4821").unwrap().is_none());
        // Uygulama yeniden açılır.
        let c = open(&dir, &v);
        assert_eq!(ready(&c).0.as_deref(), Some("t2"));
        c.session_clear();
        assert!(ready(&c).0.is_none());
        assert_eq!(v.calls(), Vec::<String>::new());
    }

    #[test]
    fn only_the_saved_login_is_touched() {
        let dir = TempDir::new("luca-only");
        let v = FakeVault::default();
        open(&dir, &v).luca_save(&luca()).unwrap();
        assert_eq!(ready(&open(&dir, &v)).1.unwrap().password, "Gz-81");
        assert_eq!(v.calls(), ["set luca_login", "get luca_login"]);

        let dir = TempDir::new("sgk-only");
        let v = FakeVault::default();
        open(&dir, &v).sgk_save(sgk_item(), &sgk_secret()).unwrap();
        assert_eq!(ready(&open(&dir, &v)).2, 1);
        let key = login_key(ENG, "4821");
        assert_eq!(v.calls(), [format!("set {key}"), format!("get {key}")]);
    }

    #[test]
    fn upgrade_moves_old_records_once() {
        let dir = TempDir::new("upgrade");
        used(&dir);
        let index = serde_json::to_string(&[sgk_item()]).unwrap();
        let secret = serde_json::to_string(&sgk_secret()).unwrap();
        let key = login_key(ENG, "4821");
        let v = FakeVault::with(&[
            (LEGACY_REFRESH_KEY, "eski"),
            (LUCA_LOGIN_KEY, OLD_LUCA),
            (LEGACY_SGK_INDEX_KEY, &index),
            (&key, &secret),
        ]);
        let c = open(&dir, &v);
        let (session, l, sgk) = ready(&c);
        assert_eq!(session.as_deref(), Some("eski"));
        let l = l.unwrap();
        assert_eq!((l.password.as_str(), l.rejected), ("Gz-81", true));
        assert_eq!(sgk, 1);
        assert!(!v.has(LEGACY_REFRESH_KEY));
        assert!(!v.has(LEGACY_SGK_INDEX_KEY));
        assert!(v.has(LUCA_LOGIN_KEY));
        v.calls();

        // İkinci açılışta yalnızca kayıtlı girişler okunur.
        let c = open(&dir, &v);
        assert_eq!(ready(&c).0.as_deref(), Some("eski"));
        assert_eq!(
            v.calls(),
            ["get luca_login".to_string(), format!("get {key}")]
        );
    }

    #[test]
    fn refused_permission_is_not_asked_again_and_again() {
        let dir = TempDir::new("deny-upgrade");
        used(&dir);
        let v = FakeVault::with(&[(LEGACY_REFRESH_KEY, "eski"), (LUCA_LOGIN_KEY, OLD_LUCA)]);
        v.deny(true);
        for _ in 0..4 {
            assert!(ready(&open(&dir, &v)).0.is_none());
        }
        assert_eq!(v.calls().len(), MAX_MIGRATION_TRIES as usize);

        let dir = TempDir::new("deny-luca");
        let v = FakeVault::default();
        let c = open(&dir, &v);
        c.luca_save(&luca()).unwrap();
        c.sgk_save(sgk_item(), &sgk_secret()).unwrap();
        v.deny(true);
        v.calls();
        for _ in 0..3 {
            assert!(c.luca_login().is_none());
            assert!(c.sgk_logins().is_empty());
        }
        assert_eq!(v.calls().len(), 2, "her tür için bir kez sorulur");
        assert_eq!(c.luca_status().problem, Some(Problem::Denied));
        assert!(c.luca_save(&luca()).is_err());

        // İzin verilip yeniden kaydedilince düzelir.
        v.deny(false);
        assert_eq!(c.luca_save(&luca()).unwrap().problem, None);
        assert!(c.luca_login().is_some());
    }

    #[test]
    fn login_during_migration_wins() {
        let dir = TempDir::new("race");
        used(&dir);
        let v = FakeVault::with(&[(LEGACY_REFRESH_KEY, "eski")]);
        let c = open(&dir, &v);
        c.session_store("yeni");
        assert_eq!(c.session_to_resume().as_deref(), Some("yeni"));
        assert!(!v.has(LEGACY_REFRESH_KEY));
    }

    #[test]
    fn record_deleted_from_the_vault_is_reported() {
        let dir = TempDir::new("missing");
        let v = FakeVault::default();
        let c = open(&dir, &v);
        c.luca_save(&luca()).unwrap();
        v.delete(LUCA_LOGIN_KEY).unwrap();
        v.calls();
        assert!(c.luca_login().is_none());
        assert!(c.luca_login().is_none());
        assert_eq!(c.luca_status().problem, Some(Problem::Missing));
        assert_eq!(v.calls().len(), 1);
    }

    #[test]
    fn rejection_survives_restart_without_the_vault() {
        let dir = TempDir::new("rejected");
        let v = FakeVault::default();
        let c = open(&dir, &v);
        c.luca_save(&luca()).unwrap();
        c.sgk_save(sgk_item(), &sgk_secret()).unwrap();
        v.calls();
        c.luca_mark_rejected();
        c.sgk_mark_rejected(ENG, "4821");
        assert!(v.calls().is_empty());
        let c = open(&dir, &v);
        assert!(c.luca_login().unwrap().rejected);
        assert!(c.sgk_list()[0].rejected);
        // Yeniden kaydetmek işareti kaldırır.
        c.luca_save(&luca()).unwrap();
        assert!(!c.luca_login().unwrap().rejected);
    }

    #[test]
    fn index_file_holds_no_secret() {
        let dir = TempDir::new("no-secret");
        let c = open(&dir, &FakeVault::default());
        let status = c.luca_save(&luca()).unwrap();
        assert_eq!((&*status.customer, &*status.user), ("12•••", "al•••"));
        c.sgk_save(sgk_item(), &sgk_secret()).unwrap();
        c.session_store("belirtec");
        let raw = std::fs::read_to_string(dir.path().join(INDEX_FILE)).unwrap();
        for s in [
            "Gz-81", "ali.veli", "12345", "Sis-1", "Isy-2", "isveren", "belirtec",
        ] {
            assert!(!raw.contains(s), "{s} dosyaya yazılmamalı");
        }
    }
}
