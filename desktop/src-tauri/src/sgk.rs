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
use crate::credentials::Credentials;

/// İşyeri girişlerinin şifre kasasındaki anahtar öneki.
const SGK_KEY_PREFIX: &str = "sgk.";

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

impl SgkIndexItem {
    pub fn is(&self, engagement_uuid: &str, suffix: &str) -> bool {
        self.engagement_uuid == engagement_uuid && self.sicil_suffix == suffix
    }

    pub fn same_as(&self, other: &Self) -> bool {
        self.is(&other.engagement_uuid, &other.sicil_suffix)
    }

    pub fn order(&self) -> (String, String) {
        (self.taxpayer_title.clone(), self.sicil_suffix.clone())
    }
}

#[derive(Serialize, Deserialize)]
pub struct SgkSecret {
    pub user: String,
    pub system_password: String,
    pub workplace_password: String,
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

fn str_field<'a>(v: &'a Value, key: &str) -> &'a str {
    v.get(key).and_then(Value::as_str).unwrap_or_default()
}

async fn call(bridge: &Bridge, method: &str, params: Value) -> Result<Value, RpcError> {
    bridge.call(method, params, crate::CALL_TIMEOUT).await
}

/// Sidecar belleğine bütün girişleri verir (kayıtlı olmayanlar düşer).
async fn push_logins(bridge: Arc<Bridge>, creds: &Credentials) {
    let logins: Vec<Value> = creds
        .sgk_logins()
        .into_iter()
        .map(|(it, s)| {
            serde_json::json!({
                "engagement_uuid": it.engagement_uuid,
                "sicil_suffix": it.sicil_suffix,
                "user": s.user,
                "system_password": s.system_password,
                "workplace_password": s.workplace_password,
                "rejected": it.rejected,
            })
        })
        .collect();
    let params = serde_json::json!({ "logins": logins });
    if let Err(e) = call(&bridge, "helper.sgk_set_logins", params).await {
        log::warn!("SGK girişleri yardımcıya verilemedi: {}", e.code);
    }
}

/// Sidecar hazır olunca kayıtlı SGK girişlerini belleğine verir.
pub async fn restore(bridge: Arc<Bridge>, creds: &Credentials) {
    if !creds.sgk_list().is_empty() {
        push_logins(bridge, creds).await;
    }
}

/// Yardımcı "şifre hatalı" dedi. Olay ön yüze de gider.
pub fn on_rejected(creds: &Credentials, data: &Value) {
    creds.sgk_mark_rejected(
        str_field(data, "engagement_uuid"),
        str_field(data, "sicil_suffix"),
    );
}

/// Kayıtlı SGK girişleri (şifresiz; kasa okunmaz).
#[tauri::command]
pub(crate) fn sgk_logins_list(creds: State<'_, Arc<Credentials>>) -> Vec<SgkIndexItem> {
    creds.sgk_list()
}

/// İşyerinin e-Bildirge girişini bu bilgisayarın şifre kasasına yazar,
/// işyerini ve "yetkiliyim" onayını sunucuya kaydeder, yardımcıya verir.
#[tauri::command]
#[allow(clippy::too_many_arguments)]
pub(crate) async fn sgk_login_save(
    state: State<'_, crate::SidecarState>,
    creds: State<'_, Arc<Credentials>>,
    engagement_uuid: String,
    taxpayer_title: String,
    sicil_suffix: String,
    label: String,
    user: String,
    system_password: String,
    workplace_password: String,
    authorized: bool,
) -> Result<Vec<SgkIndexItem>, RpcError> {
    let engagement_uuid = engagement_uuid.trim().to_lowercase();
    let sicil_suffix = sicil_suffix.trim().to_string();
    let label = label.trim().to_string();
    let user = user.trim().to_string();
    if !authorized {
        return Err(RpcError::new(
            "SGK_CONSENT_NEEDED",
            "“Bu mükellefin SGK işlemleri için yetkiliyim” onayını işaretleyin.",
        ));
    }
    if !valid_uuid(&engagement_uuid) {
        return Err(RpcError::new("CLIENT_NEEDED", "Mükellef seçin."));
    }
    if !valid_suffix(&sicil_suffix) {
        return Err(RpcError::new(
            "SGK_NUMBER_NEEDED",
            "İşyeri sicil numarasının son 4–8 hanesini yazın.",
        ));
    }
    if user.is_empty() || system_password.is_empty() || workplace_password.is_empty() {
        return Err(RpcError::new(
            "SGK_FIELDS_NEEDED",
            "Kullanıcı adı, sistem şifresi ve işyeri şifresi gerekli.",
        ));
    }
    let too_long = user.len() > 128 || system_password.len() > 256;
    if too_long || workplace_password.len() > 256 || label.chars().count() > 80 {
        return Err(RpcError::new("LOGIN_TOO_LONG", "Giriş bilgisi çok uzun."));
    }
    let Ok(bridge) = crate::current_bridge(&state) else {
        return Err(RpcError::new(
            "SIDECAR_DOWN",
            "Yardımcı çalışmıyor; biraz sonra yeniden deneyin.",
        ));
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
            return Err(RpcError::new(
                "SGK_NOT_REGISTERED",
                "İşyeri HAKAN'a kaydedilemedi. Oturumu ve bağlantıyı denetleyin.",
            ));
        }
    };
    let workplace_uuid = str_field(&w, "uuid").to_string();
    let secret = SgkSecret {
        user,
        system_password,
        workplace_password,
    };
    let item = SgkIndexItem {
        engagement_uuid,
        taxpayer_title: taxpayer_title.trim().chars().take(200).collect(),
        sicil_suffix,
        label,
        workplace_uuid,
        rejected: false,
    };
    creds.sgk_save(item, &secret)?;
    push_logins(bridge, &creds).await;
    Ok(creds.sgk_list())
}

/// "SGK girişini sil": şifre kasasından ve sunucudaki listeden çıkar.
#[tauri::command]
pub(crate) async fn sgk_login_delete(
    state: State<'_, crate::SidecarState>,
    creds: State<'_, Arc<Credentials>>,
    engagement_uuid: String,
    sicil_suffix: String,
) -> Result<Vec<SgkIndexItem>, RpcError> {
    let engagement_uuid = engagement_uuid.trim().to_lowercase();
    let sicil_suffix = sicil_suffix.trim().to_string();
    if !valid_uuid(&engagement_uuid) || !valid_suffix(&sicil_suffix) {
        return Err(RpcError::new(
            "LOGIN_NOT_FOUND",
            "Silinecek giriş bulunamadı.",
        ));
    }
    let removed = creds.sgk_delete(&engagement_uuid, &sicil_suffix)?;
    if let (Some(it), Ok(bridge)) = (removed, crate::current_bridge(&state)) {
        if !it.workplace_uuid.is_empty() {
            let params = serde_json::json!({ "workplace_uuid": it.workplace_uuid });
            if let Err(e) = call(&bridge, "helper.sgk_unregister", params).await {
                log::warn!("SGK işyeri sunucudan çıkarılamadı: {}", e.code);
            }
        }
        push_logins(bridge, &creds).await;
    }
    Ok(creds.sgk_list())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn login_keys_are_valid() {
        let k = login_key("6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f", "48210000");
        assert!(crate::secrets::valid_key(&k));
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
