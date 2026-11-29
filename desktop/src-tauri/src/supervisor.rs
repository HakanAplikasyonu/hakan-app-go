//! Sidecar'ın yeniden başlatma politikası (#204). Tauri'den bağımsızdır;
//! kabuk (`lib.rs`) sidecar kapanınca `on_exit` ile bir sonraki beklemeyi
//! alır.
//!
//! Kural: kapanan sidecar katlanarak artan beklemeyle (1, 2, 4, 8, 16 sn,
//! en çok 16 sn) yeniden başlatılır. Böylece zorla öldürülen sidecar en geç
//! 16 sn içinde kalkar (bitti tanımı: 30 sn). Bir süre (`STABLE_AFTER`)
//! sorunsuz çalışan sidecar tekrar kapanırsa sayaç sıfırlanır: ara sıra
//! düşen sidecar hep 1 sn'de, sürekli çöken sidecar seyrek denenir.

use std::time::Duration;

/// İlk yeniden başlatma beklemesi.
pub const BASE: Duration = Duration::from_secs(1);
/// En uzun bekleme.
pub const MAX: Duration = Duration::from_secs(16);
/// Bu kadar çalışan sidecar "kararlı" sayılır; sayaç sıfırlanır.
pub const STABLE_AFTER: Duration = Duration::from_secs(60);

/// Kabuğun sidecar için istediği durum.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Mode {
    /// Çalışsın; kapanırsa yeniden başlatılsın.
    Running,
    /// Kullanıcı izlemeyi duraklattı: kapalı kalsın.
    Paused,
    /// Uygulama kapanıyor: yeniden başlatma yok.
    ShuttingDown,
}

#[derive(Debug, Default)]
pub struct Backoff {
    failures: u32,
}

impl Backoff {
    /// Sidecar `ran` süre çalışıp kapandı: bir sonraki başlatmaya kadar
    /// beklenecek süre.
    pub fn on_exit(&mut self, ran: Duration) -> Duration {
        if ran >= STABLE_AFTER {
            self.failures = 0;
        }
        let shift = self.failures.min(4);
        self.failures = self.failures.saturating_add(1);
        (BASE * (1u32 << shift)).min(MAX)
    }

    /// Kullanıcı elle başlattı (ör. "İzlemeyi sürdür"): sayaç sıfırlanır.
    pub fn reset(&mut self) {
        self.failures = 0;
    }
}

/// Kapanan sidecar yeniden başlatılsın mı? Yalnızca kabuk hâlâ çalışmasını
/// istiyorsa ve kapanan süreç en son başlatılan süreçse (eski bir sürecin
/// geç gelen kapanma olayı yenisini ikiye katlamasın).
pub fn should_restart(mode: Mode, exited_generation: u64, current_generation: u64) -> bool {
    mode == Mode::Running && exited_generation == current_generation
}

/// Bu kadar başlatma denemesi üst üste başarısız olursa arayüz nedeni
/// gösterir (denetim O1: ör. güvenlik yazılımı ikiliyi engelledi).
pub const START_FAILURES_TO_REPORT: u32 = 3;
/// Bu kadar kısa çalışıp üst üste kapanırsa arayüz açıklama gösterir
/// (denetim O2: ör. durum dosyası okunamıyor).
pub const CRASHES_TO_REPORT: u32 = 5;
/// Teknik ayrıntının en uzun hâli (karakter).
const DETAIL_MAX: usize = 300;

/// Sidecar'ın sağlığı: üst üste başlatma hatası ve kısa ömürlü kapanma
/// sayısı. Sorun yoksa arayüz yalnızca "yeniden başlatılıyor" der; sınır
/// aşılınca nedeni ve tek tık eylemi gösterir.
#[derive(Debug, Default)]
pub struct Health {
    start_failures: u32,
    crashes: u32,
    detail: String,
}

/// Arayüze giden sorun (`sidecar_status.problem`, `sidecar://health`).
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize)]
pub struct Problem {
    /// `start_failed` (süreç hiç başlatılamadı) ya da `crashing` (art arda
    /// kapanıyor).
    pub kind: &'static str,
    /// Üst üste deneme / kapanma sayısı.
    pub count: u32,
    /// Teknik ayrıntı (yalnızca Ayarlar → Gelişmiş'te gösterilir).
    pub detail: String,
}

impl Health {
    /// Süreç başlatılamadı (`spawn` hatası).
    pub fn on_start_error(&mut self, err: &str) {
        self.start_failures = self.start_failures.saturating_add(1);
        self.set_detail(err);
    }

    /// Süreç başlatıldı (henüz sağlıklı sayılmaz; kapanırsa `on_exit`).
    pub fn on_spawned(&mut self) {
        self.start_failures = 0;
    }

    /// Kabuğun istemediği bir kapanma. `ran` süreç ne kadar çalıştı;
    /// `detail` son hata satırı (boş olabilir).
    pub fn on_exit(&mut self, ran: Duration, detail: &str) {
        if ran >= STABLE_AFTER {
            self.crashes = 0;
        }
        self.crashes = self.crashes.saturating_add(1);
        if !detail.trim().is_empty() {
            self.set_detail(detail);
        }
    }

    /// Süreç `STABLE_AFTER` boyunca çalıştı ya da kullanıcı elle yeniden
    /// başlattı: sayaçlar sıfırlanır.
    pub fn reset(&mut self) {
        self.start_failures = 0;
        self.crashes = 0;
        self.detail.clear();
    }

    /// Sınır aşıldıysa arayüzde gösterilecek sorun.
    pub fn problem(&self) -> Option<Problem> {
        if self.start_failures >= START_FAILURES_TO_REPORT {
            return Some(Problem {
                kind: "start_failed",
                count: self.start_failures,
                detail: self.detail.clone(),
            });
        }
        if self.crashes >= CRASHES_TO_REPORT {
            return Some(Problem {
                kind: "crashing",
                count: self.crashes,
                detail: self.detail.clone(),
            });
        }
        None
    }

    fn set_detail(&mut self, s: &str) {
        self.detail = s.trim().chars().take(DETAIL_MAX).collect();
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn backoff_grows_and_caps() {
        let mut b = Backoff::default();
        let quick = Duration::from_secs(1);
        let delays: Vec<u64> = (0..7).map(|_| b.on_exit(quick).as_secs()).collect();
        assert_eq!(delays, vec![1, 2, 4, 8, 16, 16, 16]);
    }

    #[test]
    fn worst_case_restart_is_within_30s() {
        let mut b = Backoff::default();
        for _ in 0..100 {
            assert!(b.on_exit(Duration::ZERO) <= Duration::from_secs(30));
        }
    }

    #[test]
    fn stable_run_resets_the_counter() {
        let mut b = Backoff::default();
        for _ in 0..5 {
            b.on_exit(Duration::from_secs(2));
        }
        assert_eq!(b.on_exit(STABLE_AFTER), BASE);
        assert_eq!(b.on_exit(Duration::from_secs(2)), Duration::from_secs(2));
    }

    #[test]
    fn manual_reset() {
        let mut b = Backoff::default();
        b.on_exit(Duration::ZERO);
        b.on_exit(Duration::ZERO);
        b.reset();
        assert_eq!(b.on_exit(Duration::ZERO), BASE);
    }

    #[test]
    fn restart_only_when_running_and_current() {
        assert!(should_restart(Mode::Running, 3, 3));
        assert!(
            !should_restart(Mode::Running, 2, 3),
            "eski sürecin kapanması"
        );
        assert!(!should_restart(Mode::Paused, 3, 3));
        assert!(!should_restart(Mode::ShuttingDown, 3, 3));
    }

    #[test]
    fn start_failures_are_reported_after_three() {
        let mut h = Health::default();
        h.on_start_error("erişim engellendi");
        h.on_start_error("erişim engellendi");
        assert_eq!(h.problem(), None, "iki deneme henüz sorun sayılmaz");
        h.on_start_error("  erişim engellendi (os error 5)  ");
        let p = h.problem().expect("üç başarısız başlatma");
        assert_eq!(p.kind, "start_failed");
        assert_eq!(p.count, 3);
        assert_eq!(p.detail, "erişim engellendi (os error 5)");
        h.on_spawned();
        assert_eq!(h.problem(), None);
    }

    #[test]
    fn quick_crashes_are_reported_after_five() {
        let mut h = Health::default();
        for _ in 0..4 {
            h.on_exit(Duration::from_secs(1), "ajan durumu yüklenemedi");
        }
        assert_eq!(h.problem(), None);
        h.on_exit(Duration::from_secs(1), "");
        let p = h.problem().expect("beş kısa kapanma");
        assert_eq!(p.kind, "crashing");
        assert_eq!(p.count, 5);
        assert_eq!(p.detail, "ajan durumu yüklenemedi");
        // Uzun çalışıp kapanan süreç sayacı baştan başlatır.
        h.on_exit(STABLE_AFTER, "");
        assert_eq!(h.problem(), None);
        for _ in 0..5 {
            h.on_exit(Duration::ZERO, "x");
        }
        assert!(h.problem().is_some());
        h.reset();
        assert_eq!(h.problem(), None);
    }

    #[test]
    fn detail_is_clipped() {
        let mut h = Health::default();
        for _ in 0..START_FAILURES_TO_REPORT {
            h.on_start_error(&"ş".repeat(400));
        }
        assert_eq!(h.problem().unwrap().detail.chars().count(), 300);
    }
}
