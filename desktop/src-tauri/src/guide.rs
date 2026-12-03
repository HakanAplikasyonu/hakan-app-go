//! "Neler yapabiliyorum?" izlenirken pencere düzeni (#1036): uygulama ekranın
//! soluna dar bir sütun olarak geçer, gösterinin tarayıcısı kalan yere açılır.
//! Adım listesi Luca'yı kapatmaz. Gösteri bitince pencere eski yerine döner.

use std::sync::Mutex;

use serde::Serialize;
use tauri::{AppHandle, LogicalPosition, LogicalSize, Manager, State};

/// Sütunun genişliği: adım adı ve denetimler okunur kalır.
const COLUMN: f64 = 400.0;
/// Tarayıcıya bundan az yer kalıyorsa pencereler yan yana konmaz.
const MIN_BROWSER: f64 = 640.0;
/// Ana pencerenin olağan en küçük boyu (tauri.conf.json).
const MIN_SIZE: LogicalSize<f64> = LogicalSize::new(720.0, 520.0);

#[derive(Clone, Copy, Debug, PartialEq)]
struct Area {
    x: f64,
    y: f64,
    width: f64,
    height: f64,
}

/// Tarayıcının yeri (mantıksal nokta); Go tarafındaki `helper.Rect`.
#[derive(Serialize, Debug, PartialEq)]
pub struct Rect {
    x: i32,
    y: i32,
    width: i32,
    height: i32,
}

/// Çalışma alanından uygulama sütunu ve tarayıcının yeri. Sığmıyorsa `None`.
fn split(area: Area) -> Option<(Area, Rect)> {
    let rest = area.width - COLUMN;
    if rest < MIN_BROWSER {
        return None;
    }
    let column = Area {
        width: COLUMN,
        ..area
    };
    Some((
        column,
        Rect {
            x: (area.x + COLUMN).round() as i32,
            y: area.y.round() as i32,
            width: rest.floor() as i32,
            height: area.height.floor() as i32,
        },
    ))
}

#[derive(Clone, Copy)]
struct Before {
    area: Area,
    maximized: bool,
}

/// Gösteriden önceki pencere yeri.
#[derive(Default)]
pub struct Layout(Mutex<Option<Before>>);

/// `on`: pencereyi sola alır, tarayıcının yerini döner (ekran darsa ya da
/// pencere tam ekransa `None`; tarayıcı olağan yerinde açılır). Değilse
/// pencereyi eski yerine koyar.
#[tauri::command]
pub fn guide_layout(app: AppHandle, state: State<'_, Layout>, on: bool) -> Option<Rect> {
    let window = app.get_webview_window(super::MAIN_WINDOW)?;
    let mut before = state.0.lock().unwrap();
    if !on {
        if let Some(b) = before.take() {
            let _ = window.set_size(LogicalSize::new(b.area.width, b.area.height));
            let _ = window.set_position(LogicalPosition::new(b.area.x, b.area.y));
            let _ = window.set_min_size(Some(MIN_SIZE));
            if b.maximized {
                let _ = window.maximize();
            }
        }
        return None;
    }
    if window.is_fullscreen().unwrap_or(false) {
        return None;
    }
    let monitor = window.current_monitor().ok()??;
    let scale = monitor.scale_factor();
    let work = monitor.work_area();
    let pos = work.position.to_logical::<f64>(scale);
    let size = work.size.to_logical::<f64>(scale);
    let (column, rest) = split(Area {
        x: pos.x,
        y: pos.y,
        width: size.width,
        height: size.height,
    })?;
    if before.is_none() {
        let maximized = window.is_maximized().unwrap_or(false);
        if maximized {
            let _ = window.unmaximize();
        }
        let p = window.outer_position().ok()?.to_logical::<f64>(scale);
        let s = window.inner_size().ok()?.to_logical::<f64>(scale);
        *before = Some(Before {
            area: Area {
                x: p.x,
                y: p.y,
                width: s.width,
                height: s.height,
            },
            maximized,
        });
    }
    // Başlık çubuğu ve kenarlıklar iç boya dahil değildir.
    let frame = match (window.outer_size(), window.inner_size()) {
        (Ok(o), Ok(i)) => LogicalSize::new(
            f64::from(o.width.saturating_sub(i.width)) / scale,
            f64::from(o.height.saturating_sub(i.height)) / scale,
        ),
        _ => LogicalSize::new(0.0, 0.0),
    };
    let _ = window.set_min_size(None::<LogicalSize<f64>>);
    let _ = window.set_size(LogicalSize::new(
        column.width - frame.width,
        column.height - frame.height,
    ));
    let _ = window.set_position(LogicalPosition::new(column.x, column.y));
    Some(rest)
}

#[cfg(test)]
mod tests {
    use super::{split, Area, COLUMN};

    #[test]
    fn browser_never_overlaps_the_column() {
        let area = Area {
            x: 0.0,
            y: 25.0,
            width: 1440.0,
            height: 830.0,
        };
        let (column, rest) = split(area).unwrap();
        assert_eq!(column.width, COLUMN);
        assert_eq!(f64::from(rest.x), column.x + column.width);
        assert_eq!(f64::from(rest.x + rest.width), area.x + area.width);
        assert_eq!((rest.y, rest.height), (25, 830));
    }

    #[test]
    fn narrow_screen_keeps_the_window() {
        assert!(split(Area {
            x: 0.0,
            y: 0.0,
            width: 1000.0,
            height: 700.0
        })
        .is_none());
    }
}
