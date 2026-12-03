//! HAKAN oturumunun yenileme belirteci (#1033): uygulama veri klasöründe,
//! yalnızca bu kullanıcının okuyabildiği bir dosyada (macOS / Linux `0600`,
//! Windows'ta DPAPI ile şifreli). OS şifre kasasından daha zayıf bir
//! saklamadır; karşılığında uygulama kasa izni istemeden açılır. Belirteç her
//! kullanımda yenilenir, eskisi yeniden kullanılırsa sunucu oturumu kapatır.
//! Luca ve SGK şifreleri bu dosyaya ASLA yazılmaz.

use std::fs;
use std::io::{self, Write};
use std::path::{Path, PathBuf};

const SESSION_FILE: &str = "session.dat";

/// Yalnızca bu kullanıcının okuyabildiği dosyayı bölünmeden yazar.
pub fn write_private(path: &Path, body: &[u8]) -> io::Result<()> {
    if let Some(dir) = path.parent() {
        fs::create_dir_all(dir)?;
    }
    let mut tmp = path.as_os_str().to_owned();
    tmp.push(".tmp");
    let tmp = PathBuf::from(tmp);
    match fs::remove_file(&tmp) {
        Ok(()) => {}
        Err(e) if e.kind() == io::ErrorKind::NotFound => {}
        Err(e) => return Err(e),
    }
    let mut opts = fs::OpenOptions::new();
    opts.write(true).create_new(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        opts.mode(0o600);
    }
    let mut f = opts.open(&tmp)?;
    f.write_all(body)?;
    f.sync_all()?;
    drop(f);
    fs::rename(&tmp, path)
}

pub struct SessionFile {
    path: PathBuf,
}

impl SessionFile {
    pub fn new(dir: &Path) -> Self {
        Self {
            path: dir.join(SESSION_FILE),
        }
    }

    pub fn exists(&self) -> bool {
        self.path.exists()
    }

    /// Dosya yoksa ya da çözülemiyorsa `None`. Hata metni içerik taşımaz.
    pub fn load(&self) -> Option<String> {
        let raw = match fs::read(&self.path) {
            Ok(raw) => raw,
            Err(e) => {
                if e.kind() != io::ErrorKind::NotFound {
                    log::warn!("oturum dosyası okunamadı: {}", e.kind());
                }
                return None;
            }
        };
        let token = match protect::open(&raw) {
            Ok(plain) => String::from_utf8(plain).ok(),
            Err(e) => {
                log::warn!("oturum dosyası çözülemedi: {}", e.kind());
                None
            }
        };
        token.filter(|t| !t.is_empty())
    }

    pub fn store(&self, token: &str) -> io::Result<()> {
        write_private(&self.path, &protect::seal(token.as_bytes())?)
    }

    pub fn clear(&self) -> io::Result<()> {
        match fs::remove_file(&self.path) {
            Err(e) if e.kind() != io::ErrorKind::NotFound => Err(e),
            _ => Ok(()),
        }
    }
}

#[cfg(not(windows))]
mod protect {
    use std::io;

    // Koruma dosya izninden gelir (0600).
    pub fn seal(plain: &[u8]) -> io::Result<Vec<u8>> {
        Ok(plain.to_vec())
    }

    pub fn open(raw: &[u8]) -> io::Result<Vec<u8>> {
        Ok(raw.to_vec())
    }
}

/// Windows DPAPI: yalnızca aynı Windows kullanıcısı çözebilir.
#[cfg(windows)]
mod protect {
    use std::{io, ptr, slice};

    use windows_sys::Win32::Foundation::LocalFree;
    use windows_sys::Win32::Security::Cryptography::{
        CryptProtectData, CryptUnprotectData, CRYPTPROTECT_UI_FORBIDDEN, CRYPT_INTEGER_BLOB,
    };

    fn blob(data: &[u8]) -> io::Result<CRYPT_INTEGER_BLOB> {
        Ok(CRYPT_INTEGER_BLOB {
            cbData: u32::try_from(data.len())
                .map_err(|_| io::Error::from(io::ErrorKind::InvalidInput))?,
            pbData: data.as_ptr().cast_mut(),
        })
    }

    /// # Safety
    /// `out`, başarılı bir DPAPI çağrısının doldurduğu blob olmalı.
    unsafe fn take(out: CRYPT_INTEGER_BLOB) -> Vec<u8> {
        let bytes = slice::from_raw_parts(out.pbData, out.cbData as usize).to_vec();
        LocalFree(out.pbData.cast());
        bytes
    }

    pub fn seal(plain: &[u8]) -> io::Result<Vec<u8>> {
        let input = blob(plain)?;
        let mut out = CRYPT_INTEGER_BLOB {
            cbData: 0,
            pbData: ptr::null_mut(),
        };
        // SAFETY: `input` çağrı boyunca yaşayan dilimi gösterir; `out` başarıda
        // sistemin ayırdığı belleği alır ve `take` onu bırakır.
        unsafe {
            if CryptProtectData(
                &input,
                ptr::null(),
                ptr::null(),
                ptr::null(),
                ptr::null(),
                CRYPTPROTECT_UI_FORBIDDEN,
                &mut out,
            ) == 0
            {
                return Err(io::Error::last_os_error());
            }
            Ok(take(out))
        }
    }

    pub fn open(raw: &[u8]) -> io::Result<Vec<u8>> {
        let input = blob(raw)?;
        let mut out = CRYPT_INTEGER_BLOB {
            cbData: 0,
            pbData: ptr::null_mut(),
        };
        // SAFETY: `seal` ile aynı.
        unsafe {
            if CryptUnprotectData(
                &input,
                ptr::null_mut(),
                ptr::null(),
                ptr::null(),
                ptr::null(),
                CRYPTPROTECT_UI_FORBIDDEN,
                &mut out,
            ) == 0
            {
                return Err(io::Error::last_os_error());
            }
            Ok(take(out))
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::credentials::tests::TempDir;

    #[test]
    fn token_roundtrip_and_clear() {
        let dir = TempDir::new("session");
        let s = SessionFile::new(dir.path());
        assert_eq!(s.load(), None);
        s.store("ilk").unwrap();
        s.store("ikinci").unwrap();
        assert_eq!(s.load().as_deref(), Some("ikinci"));
        s.clear().unwrap();
        s.clear().unwrap();
        assert!(!s.exists());
        assert_eq!(s.load(), None);
    }

    #[cfg(unix)]
    #[test]
    fn only_the_user_can_read_the_file() {
        use std::os::unix::fs::PermissionsExt;
        let dir = TempDir::new("session-mode");
        let s = SessionFile::new(dir.path());
        s.store("x").unwrap();
        let mode = fs::metadata(dir.path().join(SESSION_FILE))
            .unwrap()
            .permissions()
            .mode();
        assert_eq!(mode & 0o777, 0o600);
    }

    #[cfg(windows)]
    #[test]
    fn file_is_not_plain_text_on_windows() {
        let dir = TempDir::new("session-dpapi");
        let s = SessionFile::new(dir.path());
        s.store("gizli-belirtec").unwrap();
        let raw = fs::read(dir.path().join(SESSION_FILE)).unwrap();
        assert!(!raw.windows(5).any(|w| w == b"gizli"));
    }
}
