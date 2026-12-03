//! İzinler ekranı (#1045): sistemin HAKAN'a verdiği izinlerin şu anki durumu,
//! izni isteme ve sistem ayarlarının doğru sayfasını açma. Durum her seferinde
//! sistemden okunur, saklanmaz.
//!
//! Klasör erişimi yardımcıdan (`watch.check`), şifre kasası `credentials`tan
//! gelir; burada yalnız kabuğun bildiği ikisi vardır.

use serde::{Deserialize, Serialize};
use tauri::AppHandle;
use tauri_plugin_autostart::ManagerExt;

use crate::bridge::RpcError;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
#[cfg_attr(not(target_os = "macos"), allow(dead_code))]
pub enum Access {
    Granted,
    /// Kullanıcı ya da yönetici sistem ayarlarından kapatmış.
    Denied,
    /// Henüz sorulmadı; istenince sistem sorar.
    NotAsked,
    /// HAKAN'ın kendi seçimi kapalı (açılışta başlatma).
    Off,
    /// Sistem söylemiyor.
    Unknown,
}

#[derive(Debug, Serialize)]
pub struct Permissions {
    notifications: Access,
    autostart: Access,
    /// Sistemde klasör erişiminin açılabileceği bir ayar sayfası var.
    folder_page: bool,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Page {
    Notifications,
    Autostart,
    Folders,
}

#[tauri::command]
pub async fn permission_states(app: AppHandle) -> Permissions {
    Permissions {
        notifications: system::notifications(&app).await,
        autostart: match app.autolaunch().is_enabled() {
            Ok(true) if system::autostart_blocked(&app) => Access::Denied,
            Ok(true) => Access::Granted,
            Ok(false) => Access::Off,
            Err(_) => Access::Unknown,
        },
        folder_page: cfg!(target_os = "macos"),
    }
}

/// Bildirim iznini sistemden ister; yeni durumu döner.
#[tauri::command]
pub async fn permission_request_notifications(app: AppHandle) -> Access {
    system::request_notifications().await;
    system::notifications(&app).await
}

/// İznin sistem ayarlarındaki sayfasını açar. Adresler sabittir; ön yüz adres
/// veremez.
#[tauri::command]
pub fn permission_open(app: AppHandle, page: Page) -> Result<(), RpcError> {
    system::open(page, &app.config().identifier).map_err(|e| {
        log::warn!("sistem ayarı açılamadı ({page:?}): {e}");
        RpcError::new("SYSTEM_PAGE_NOT_OPENED", "Sistem ayarları açılamadı.")
    })
}

#[cfg(target_os = "macos")]
mod system {
    use std::ptr::NonNull;
    use std::sync::Mutex;
    use std::time::Duration;

    use block2::RcBlock;
    use objc2::runtime::Bool;
    use objc2_foundation::{NSBundle, NSError, NSString, NSURL};
    use objc2_service_management::{SMAppService, SMAppServiceStatus};
    use objc2_user_notifications::{
        UNAuthorizationOptions, UNAuthorizationStatus, UNNotificationSettings,
        UNUserNotificationCenter,
    };
    use tauri::{AppHandle, Manager};
    use tokio::sync::oneshot;

    use super::{Access, Page};

    /// Kullanıcı sistemin sorusunu okurken beklenen en uzun süre.
    const ASK_TIMEOUT: Duration = Duration::from_secs(120);

    /// Paketlenmemiş ikilide (`tauri dev`) bildirim merkezi süreci durdurur.
    fn bundled() -> bool {
        let b = NSBundle::mainBundle();
        b.bundleIdentifier().is_some() && b.bundlePath().to_string().ends_with(".app")
    }

    fn read() -> oneshot::Receiver<Access> {
        let (tx, rx) = oneshot::channel();
        let tx = Mutex::new(Some(tx));
        let done = RcBlock::new(move |s: NonNull<UNNotificationSettings>| {
            // SAFETY: sistem geçerli bir ayar nesnesi verir; blok bitene dek yaşar.
            let status = unsafe { s.as_ref() }.authorizationStatus();
            let access = match status {
                UNAuthorizationStatus::NotDetermined => Access::NotAsked,
                UNAuthorizationStatus::Denied => Access::Denied,
                _ => Access::Granted,
            };
            if let Some(tx) = tx.lock().unwrap().take() {
                let _ = tx.send(access);
            }
        });
        UNUserNotificationCenter::currentNotificationCenter()
            .getNotificationSettingsWithCompletionHandler(&done);
        rx
    }

    pub async fn notifications(_app: &AppHandle) -> Access {
        if !bundled() {
            return Access::Unknown;
        }
        match tokio::time::timeout(Duration::from_secs(5), read()).await {
            Ok(Ok(a)) => a,
            _ => Access::Unknown,
        }
    }

    fn ask() -> oneshot::Receiver<()> {
        let (tx, rx) = oneshot::channel();
        let tx = Mutex::new(Some(tx));
        let done = RcBlock::new(move |_: Bool, e: *mut NSError| {
            // SAFETY: hata varsa geçerli bir nesnedir, yoksa null.
            if let Some(e) = unsafe { e.as_ref() } {
                log::warn!("bildirim izni istenemedi: {}", e.localizedDescription());
            }
            if let Some(tx) = tx.lock().unwrap().take() {
                let _ = tx.send(());
            }
        });
        UNUserNotificationCenter::currentNotificationCenter()
            .requestAuthorizationWithOptions_completionHandler(
                UNAuthorizationOptions::Alert | UNAuthorizationOptions::Sound,
                &done,
            );
        rx
    }

    pub async fn request_notifications() {
        if bundled() {
            let _ = tokio::time::timeout(ASK_TIMEOUT, ask()).await;
        }
    }

    /// Açılış kaydı duruyor ama kullanıcı Oturum Açma Öğeleri'nden kapatmış
    /// (macOS 13+). Dosya adı eklentininki: uygulamanın adı.
    pub fn autostart_blocked(app: &AppHandle) -> bool {
        if !objc2::available!(macos = 13.0) {
            return false;
        }
        let Ok(home) = app.path().home_dir() else {
            return false;
        };
        let file = home
            .join("Library/LaunchAgents")
            .join(format!("{}.plist", app.package_info().name));
        let url = NSURL::fileURLWithPath(&NSString::from_str(&file.to_string_lossy()));
        // SAFETY: yalnız durum okur; sınıf macOS 13'te vardır.
        unsafe { SMAppService::statusForLegacyURL(&url) == SMAppServiceStatus::RequiresApproval }
    }

    pub fn address(page: Page, identifier: &str, ventura: bool) -> String {
        match (page, ventura) {
            (Page::Notifications, true) => {
                format!("x-apple.systempreferences:com.apple.Notifications-Settings.extension?id={identifier}")
            }
            (Page::Notifications, false) => {
                "x-apple.systempreferences:com.apple.preference.notifications".into()
            }
            (Page::Autostart, true) => {
                "x-apple.systempreferences:com.apple.LoginItems-Settings.extension".into()
            }
            (Page::Autostart, false) => {
                "x-apple.systempreferences:com.apple.preferences.users".into()
            }
            (Page::Folders, _) => {
                "x-apple.systempreferences:com.apple.preference.security?Privacy_FilesAndFolders"
                    .into()
            }
        }
    }

    pub fn open(page: Page, identifier: &str) -> Result<(), String> {
        let url = address(page, identifier, objc2::available!(macos = 13.0));
        let status = std::process::Command::new("/usr/bin/open")
            .arg(url)
            .status()
            .map_err(|e| e.to_string())?;
        if status.success() {
            Ok(())
        } else {
            Err(status.to_string())
        }
    }
}

#[cfg(windows)]
mod system {
    use tauri::AppHandle;
    use windows_registry::CURRENT_USER;

    use super::{Access, Page};

    const ALL: &str = r"Software\Microsoft\Windows\CurrentVersion\PushNotifications";
    const PER_APP: &str = r"Software\Microsoft\Windows\CurrentVersion\Notifications\Settings";

    fn off(key: &str, value: &str) -> bool {
        CURRENT_USER
            .open(key)
            .and_then(|k| k.get_u32(value))
            .is_ok_and(|v| v == 0)
    }

    /// Windows izin sormaz; kullanıcı bütün bildirimleri ya da yalnız HAKAN'ı
    /// kapatmış olabilir.
    pub async fn notifications(app: &AppHandle) -> Access {
        let own = format!(r"{PER_APP}\{}", app.config().identifier);
        if off(ALL, "ToastEnabled") || off(&own, "Enabled") {
            Access::Denied
        } else {
            Access::Granted
        }
    }

    pub async fn request_notifications() {}

    /// Görev Yöneticisi'nden kapatma eklentinin okuduğu durumda zaten var.
    pub fn autostart_blocked(_app: &AppHandle) -> bool {
        false
    }

    pub fn open(page: Page, _identifier: &str) -> Result<(), String> {
        let url = match page {
            Page::Notifications => "ms-settings:notifications",
            Page::Autostart => "ms-settings:startupapps",
            Page::Folders => return Err("bu sistemde sayfası yok".into()),
        };
        std::process::Command::new("explorer.exe")
            .arg(url)
            .spawn()
            .map(|_| ())
            .map_err(|e| e.to_string())
    }
}

#[cfg(not(any(target_os = "macos", windows)))]
mod system {
    use tauri::AppHandle;

    use super::{Access, Page};

    pub async fn notifications(_app: &AppHandle) -> Access {
        Access::Unknown
    }

    pub async fn request_notifications() {}

    pub fn autostart_blocked(_app: &AppHandle) -> bool {
        false
    }

    pub fn open(_page: Page, _identifier: &str) -> Result<(), String> {
        Err("bu sistemde sayfası yok".into())
    }
}

#[cfg(all(test, target_os = "macos"))]
mod tests {
    use super::{system::address, Page};

    #[test]
    fn pages_open_system_settings_only() {
        for page in [Page::Notifications, Page::Autostart, Page::Folders] {
            for ventura in [true, false] {
                let a = address(page, "app.hakan.desktop", ventura);
                assert!(a.starts_with("x-apple.systempreferences:com.apple."), "{a}");
            }
        }
        assert!(address(Page::Notifications, "app.x", true).ends_with("?id=app.x"));
    }
}
