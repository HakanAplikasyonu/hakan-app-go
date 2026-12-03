//! OS şifre kasası: macOS Anahtar Zinciri, Windows Kimlik Bilgisi Yöneticisi,
//! Linux Secret Service. Yalnızca Luca ve SGK şifreleri burada durur ve
//! yalnızca `credentials.rs` üzerinden kullanılır (#1033): kullanıcı bir giriş
//! kaydetmedikçe kasaya hiç gidilmez. Ön yüze açık kasa komutu yoktur.

use keyring::Entry;

pub const SERVICE: &str = "app.hakan.desktop";

/// Kayıtlı Luca girişi.
pub const LUCA_LOGIN_KEY: &str = "luca_login";

/// Eski sürümlerin oturum belirteci; yalnızca bir kez taşınıp silinir.
pub const LEGACY_REFRESH_KEY: &str = "refresh_token";

/// Eski sürümlerin SGK dizini; yalnızca bir kez taşınıp silinir.
pub const LEGACY_SGK_INDEX_KEY: &str = "sgk_logins";

/// Şifre kasası. Testler erişimleri sayan sahtesini kullanır.
pub trait Vault: Send + Sync {
    /// Kayıt yoksa `Ok(None)`; izin reddi ya da kilitli kasa `Err`.
    fn get(&self, key: &str) -> Result<Option<String>, String>;
    fn set(&self, key: &str, value: &str) -> Result<(), String>;
    /// Kayıt yoksa da `Ok`.
    fn delete(&self, key: &str) -> Result<(), String>;
}

/// Gerçek OS kasası.
pub struct OsVault;

/// Anahtar adı: küçük harf, rakam, `_ . -`; 1–64 karakter.
pub fn valid_key(key: &str) -> bool {
    !key.is_empty()
        && key.len() <= 64
        && key.bytes().all(|c| {
            c.is_ascii_lowercase() || c.is_ascii_digit() || matches!(c, b'_' | b'.' | b'-')
        })
}

fn entry(key: &str) -> Result<Entry, String> {
    if !valid_key(key) {
        return Err(format!("geçersiz anahtar adı: {key:?}"));
    }
    Entry::new(SERVICE, key).map_err(|e| e.to_string())
}

impl Vault for OsVault {
    fn get(&self, key: &str) -> Result<Option<String>, String> {
        match entry(key)?.get_password() {
            Ok(v) => Ok(Some(v)),
            Err(keyring::Error::NoEntry) => Ok(None),
            Err(e) => Err(e.to_string()),
        }
    }

    fn set(&self, key: &str, value: &str) -> Result<(), String> {
        entry(key)?.set_password(value).map_err(|e| e.to_string())
    }

    fn delete(&self, key: &str) -> Result<(), String> {
        match entry(key)?.delete_credential() {
            Ok(()) | Err(keyring::Error::NoEntry) => Ok(()),
            Err(e) => Err(e.to_string()),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn key_names() {
        assert!(valid_key(LUCA_LOGIN_KEY));
        assert!(valid_key(LEGACY_REFRESH_KEY));
        assert!(valid_key(LEGACY_SGK_INDEX_KEY));
        assert!(!valid_key(""));
        assert!(!valid_key("API"));
        assert!(!valid_key("a/b"));
        assert!(!valid_key(&"a".repeat(65)));
    }

    /// Gerçek OS kasasıyla; masaüstü oturumu gerektirdiği için varsayılan
    /// olarak atlanır: `cargo test --lib -- --ignored keychain`.
    #[test]
    #[ignore]
    fn keychain_roundtrip() {
        let key = "test.roundtrip";
        OsVault.delete(key).unwrap();
        assert_eq!(OsVault.get(key).unwrap(), None);
        OsVault.set(key, "s3cr3t").unwrap();
        assert_eq!(OsVault.get(key).unwrap().as_deref(), Some("s3cr3t"));
        OsVault.delete(key).unwrap();
        assert_eq!(OsVault.get(key).unwrap(), None);
    }
}
