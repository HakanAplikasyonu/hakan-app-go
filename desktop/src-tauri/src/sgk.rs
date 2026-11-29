//! SGK girişleri (sözleşme 1.7): e-Bildirge kullanıcı adı, sistem şifresi
//! ve işyeri şifresi işyeri başına YALNIZCA bu bilgisayarın OS şifre
//! kasasında durur (anahtar `sgk.<mükellef>.<sicil son haneleri>`). Ön yüze
//! şifre dönmez; sidecar'a yalnızca belleğe verilir
//! (`helper.sgk_set_logins`). Sunucuya giden: sicil numarasının son haneleri,
//! işyeri adı ve "Bu mükellefin SGK işlemleri için yetkiliyim" onayı
//! (`helper.sgk_register`). Hata metinleri hiçbir giriş değeri içermez.

use std::sync::Arc;

use serde::{Deserialize, Serialize};
use serde_json::Value;
use tauri::State;

use crate::bridge::{Bridge, RpcError};
use crate::secrets;

/// Kayıtlı işyerlerinin dizini (şifresiz; yalnızca kabuk).
pub const SGK_INDEX_KEY: &str = "sgk_logins";
/// İşyeri girişlerinin anahtar öneki.
pub const SGK_KEY_PREFIX: &str = "sgk.";

/// Ön yüzün erişemeyeceği SGK anahtarları.
pub fn reserved(key: &str) -> bool {
    key == SGK_INDEX_KEY || key.starts_with(SGK_KEY_PREFIX)
}

#[derive(Serialize, Deserialize, Clone, Debug, PartialEq)]
pub struct SgkIndexItem {
    pub engagement_uuid: String,
    #[serde(default)]
    pub taxpayer_title: String,
    pub sicil_suffix: String,
    #[serde(default)]
    pub label: String,
    #[serde(default)]
    pub workplace_uuid: String,
    /// SGK şifreyi bir kez reddetti: yeniden kaydedilene kadar denenmez.
    #[serde(default)]
    pub rejected: bool,
}

#[derive(Serialize, Deserialize)]
struct SgkSecret {
    user: String,
    system_password: String,
    workplace_password: String,
}

fn valid_uuid(s: &str) -> bool {
    if s.len() != 36 {
        return false;
    }
    for (i, c) in s.bytes().enumerate() {
        let ok = match i {
            8 | 13 | 18 | 23 => c == b'-',
            _ => c.is_ascii_digit() || (b'a'..=b'f').contains(&c),
        };
        if !ok {
            return false;
        }
    }
    true
}

fn valid_suffix(s: &str) -> bool {
    (4..=8).contains(&s.len()) && s.bytes().all(|c| c.is_ascii_digit())
}

/// Şifre kasası anahtarı: `sgk.<engagement-uuid>.<suffix>` (en çok 49 karakter).
pub fn login_key(engagement_uuid: &str, suffix: &str) -> String {
    format!("{SGK_KEY_PREFIX}{engagement_uuid}.{suffix}")
}

fn same(it: &SgkIndexItem, engagement_uuid: &str, suffix: &str) -> bool {
    it.engagement_uuid == engagement_uuid && it.sicil_suffix == suffix
}

fn order(it: &SgkIndexItem) -> (String, String) {
    (it.taxpayer_title.clone(), it.sicil_suffix.clone())
}

fn str_field<'a>(v: &'a Value, key: &str) -> &'a str {
    v.get(key).and_then(Value::as_str).unwrap_or_default()
}

async fn call(bridge: &Bridge, method: &str, params: Value) -> Result<Value, RpcError> {
    bridge.call(method, params, crate::CALL_TIMEOUT).await
}

fn load_index() -> Vec<SgkIndexItem> {
    match secrets::load(SGK_INDEX_KEY) {
        Ok(Some(raw)) => serde_json::from_str(&raw).unwrap_or_default(),
        Ok(None) => Vec::new(),
        Err(e) => {
            log::warn!("SGK girişleri dizini okunamadı: {e}");
            Vec::new()
        }
    }
}

fn save_index(items: &[SgkIndexItem]) -> Result<(), String> {
    if items.is_empty() {
        return secrets::remove(SGK_INDEX_KEY);
    }
    let raw =
        serde_json::to_string(items).map_err(|_| "SGK girişleri hazırlanamadı.".to_string())?;
    secrets::store(SGK_INDEX_KEY, &raw)
}

/// Sidecar belleğine bütün girişleri verir (kayıtlı olmayanlar düşer).
async fn push_logins(bridge: Arc<Bridge>) {
    let mut logins = Vec::new();
    for it in load_index() {
        let key = login_key(&it.engagement_uuid, &it.sicil_suffix);
        let raw = match secrets::load(&key) {
            Ok(Some(raw)) => raw,
            _ => continue,
        };
        let Ok(s) = serde_json::from_str::<SgkSecret>(&raw) else {
            continue;
        };
        logins.push(serde_json::json!({
            "engagement_uuid": it.engagement_uuid,
            "sicil_suffix": it.sicil_suffix,
            "user": s.user,
            "system_password": s.system_password,
            "workplace_password": s.workplace_password,
            "rejected": it.rejected,
        }));
    }
    let params = serde_json::json!({ "logins": logins });
    if let Err(e) = call(&bridge, "helper.sgk_set_logins", params).await {
        log::warn!("SGK girişleri yardımcıya verilemedi: {}", e.code);
    }
}

/// Sidecar hazır olunca kayıtlı SGK girişlerini belleğine verir.
pub fn restore(bridge: Arc<Bridge>) {
    if load_index().is_empty() {
        return;
    }
    tauri::async_runtime::spawn(push_logins(bridge));
}

/// Yardımcı "şifre hatalı" dedi: işaret dizine yazılır (tek deneme kuralı
/// uygulama yeniden açılınca da geçerli). Olay ön yüze de gider.
pub fn on_rejected(data: &Value) {
    let eng = str_field(data, "engagement_uuid");
    let suffix = str_field(data, "sicil_suffix");
    let mut items = load_index();
    let mut changed = false;
    for it in items.iter_mut() {
        if same(it, eng, suffix) && !it.rejected {
            it.rejected = true;
            changed = true;
        }
    }
    if changed {
        if let Err(e) = save_index(&items) {
            log::warn!("SGK girişi işareti yazılamadı: {e}");
        }
    }
}

/// Kayıtlı SGK girişleri (şifresiz).
#[tauri::command]
pub(crate) fn sgk_logins_list() -> Vec<SgkIndexItem> {
    load_index()
}

/// İşyerinin e-Bildirge girişini bu bilgisayarın şifre kasasına yazar,
/// işyerini ve "yetkiliyim" onayını sunucuya kaydeder, yardımcıya verir.
#[tauri::command]
#[allow(clippy::too_many_arguments)]
pub(crate) async fn sgk_login_save(
    state: State<'_, crate::SidecarState>,
    engagement_uuid: String,
    taxpayer_title: String,
    sicil_suffix: String,
    label: String,
    user: String,
    system_password: String,
    workplace_password: String,
    authorized: bool,
) -> Result<Vec<SgkIndexItem>, String> {
    let engagement_uuid = engagement_uuid.trim().to_lowercase();
    let sicil_suffix = sicil_suffix.trim().to_string();
    let label = label.trim().to_string();
    let user = user.trim().to_string();
    if !authorized {
        return Err("“Bu mükellefin SGK işlemleri için yetkiliyim” onayını işaretleyin.".into());
    }
    if !valid_uuid(&engagement_uuid) {
        return Err("Mükellef seçin.".into());
    }
    if !valid_suffix(&sicil_suffix) {
        return Err("İşyeri sicil numarasının son 4–8 hanesini yazın.".into());
    }
    if user.is_empty() || system_password.is_empty() || workplace_password.is_empty() {
        return Err("Kullanıcı adı, sistem şifresi ve işyeri şifresi gerekli.".into());
    }
    let too_long = user.len() > 128 || system_password.len() > 256;
    if too_long || workplace_password.len() > 256 || label.chars().count() > 80 {
        return Err("Giriş bilgisi çok uzun.".into());
    }
    let Ok(bridge) = crate::current_bridge(&state) else {
        return Err("Yardımcı çalışmıyor; biraz sonra yeniden deneyin.".into());
    };
    // Önce sunucu kaydı (şifresiz): onay olmadan şifre kasasına yazılmaz.
    let params = serde_json::json!({
        "engagement_uuid": engagement_uuid,
        "sicil_suffix": sicil_suffix,
        "label": label,
        "authorized": true,
    });
    let w = match call(&bridge, "helper.sgk_register", params).await {
        Ok(w) => w,
        Err(e) => {
            log::warn!("SGK işyeri kaydedilemedi: {}", e.code);
            return Err("İşyeri HAKAN'a kaydedilemedi. Oturumu ve bağlantıyı denetleyin.".into());
        }
    };
    let workplace_uuid = str_field(&w, "uuid").to_string();
    let secret = SgkSecret {
        user,
        system_password,
        workplace_password,
    };
    let raw =
        serde_json::to_string(&secret).map_err(|_| "Giriş bilgisi hazırlanamadı.".to_string())?;
    let key = login_key(&engagement_uuid, &sicil_suffix);
    if let Err(e) = secrets::store(&key, &raw) {
        log::error!("SGK girişi şifre kasasına yazılamadı: {e}");
        return Err("SGK girişi bu bilgisayarın şifre kasasına kaydedilemedi.".into());
    }
    let mut items = load_index();
    items.retain(|it| !same(it, &engagement_uuid, &sicil_suffix));
    items.push(SgkIndexItem {
        engagement_uuid,
        taxpayer_title: taxpayer_title.trim().chars().take(200).collect(),
        sicil_suffix,
        label,
        workplace_uuid,
        rejected: false,
    });
    items.sort_by_key(order);
    if let Err(e) = save_index(&items) {
        log::error!("SGK girişleri dizini yazılamadı: {e}");
        return Err("SGK girişi kaydedilemedi.".into());
    }
    push_logins(bridge).await;
    Ok(items)
}

/// "SGK girişini sil": şifre kasasından ve sunucudaki listeden çıkar.
#[tauri::command]
pub(crate) async fn sgk_login_delete(
    state: State<'_, crate::SidecarState>,
    engagement_uuid: String,
    sicil_suffix: String,
) -> Result<Vec<SgkIndexItem>, String> {
    let engagement_uuid = engagement_uuid.trim().to_lowercase();
    let sicil_suffix = sicil_suffix.trim().to_string();
    if !valid_uuid(&engagement_uuid) || !valid_suffix(&sicil_suffix) {
        return Err("Silinecek giriş bulunamadı.".into());
    }
    let mut items = load_index();
    let workplace = items
        .iter()
        .find(|it| same(it, &engagement_uuid, &sicil_suffix))
        .map(|it| it.workplace_uuid.clone())
        .unwrap_or_default();
    let key = login_key(&engagement_uuid, &sicil_suffix);
    if let Err(e) = secrets::remove(&key) {
        log::error!("SGK girişi silinemedi: {e}");
        return Err("SGK girişi silinemedi.".into());
    }
    items.retain(|it| !same(it, &engagement_uuid, &sicil_suffix));
    if let Err(e) = save_index(&items) {
        log::error!("SGK girişleri dizini yazılamadı: {e}");
        return Err("SGK girişi silinemedi.".into());
    }
    if let Ok(bridge) = crate::current_bridge(&state) {
        if !workplace.is_empty() {
            let params = serde_json::json!({ "workplace_uuid": workplace });
            if let Err(e) = call(&bridge, "helper.sgk_unregister", params).await {
                log::warn!("SGK işyeri sunucudan çıkarılamadı: {}", e.code);
            }
        }
        push_logins(bridge).await;
    }
    Ok(items)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn keys_are_valid_and_reserved() {
        let k = login_key("6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f", "48210000");
        assert!(secrets::valid_key(&k));
        assert!(reserved(&k));
        assert!(reserved(SGK_INDEX_KEY));
        assert!(!reserved("api_token"));
    }

    #[test]
    fn input_rules() {
        assert!(valid_uuid("6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f"));
        assert!(!valid_uuid("6F1D2E3C-4B5A-4C7D-8E9F-0A1B2C3D4E5F"));
        assert!(!valid_uuid("yok"));
        assert!(valid_suffix("4821"));
        assert!(!valid_suffix("48"));
        assert!(!valid_suffix("48a1"));
        assert!(!valid_suffix("123456789"));
    }

    #[test]
    fn index_has_no_secret_fields() {
        let it = SgkIndexItem {
            engagement_uuid: "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f".into(),
            taxpayer_title: "Zeytin Gıda".into(),
            sicil_suffix: "4821".into(),
            label: "Merkez".into(),
            workplace_uuid: String::new(),
            rejected: false,
        };
        let raw = serde_json::to_string(&it).unwrap();
        assert!(!raw.contains("password"));
        assert!(!raw.contains("user"));
    }
}
