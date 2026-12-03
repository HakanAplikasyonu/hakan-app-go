//! Kabuğun kendi yazdığı metinler (tepsi menüsü, sistem pencereleri,
//! bildirim) iki dilde (#1045). Dili arayüz `set_language` ile söyler; o ana
//! kadar Türkçe. Metinler `texts/tr.json` ve `texts/en.json` içindedir.
//! Hatalar burada değildir: kodla gider, arayüz kendi dilinde yazar.

use std::collections::HashMap;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::LazyLock;

use serde_json::Value;

type Table = HashMap<String, String>;

fn table(json: &str) -> Table {
    serde_json::from_str(json).expect("metin dosyası okunamadı")
}

static TR: LazyLock<Table> = LazyLock::new(|| table(include_str!("../texts/tr.json")));
static EN: LazyLock<Table> = LazyLock::new(|| table(include_str!("../texts/en.json")));
/// Yardımcının metinleri (`sidecar/notes`): tepsi menüsü dosya nedenini yazar.
static NOTES_EN: LazyLock<Table> =
    LazyLock::new(|| table(include_str!("../../sidecar/notes/en.json")));

static ENGLISH: AtomicBool = AtomicBool::new(false);

/// Arayüzün dili. Değiştiyse `true`.
pub fn set_language(language: &str) -> bool {
    let english = language == "en";
    ENGLISH.swap(english, Ordering::SeqCst) != english
}

fn english() -> bool {
    ENGLISH.load(Ordering::SeqCst)
}

fn fill(text: &str, args: &[(&str, &str)]) -> String {
    args.iter().fold(text.to_string(), |t, (name, value)| {
        t.replace(&format!("{{{{{name}}}}}"), value)
    })
}

fn say_in(english: bool, key: &str, args: &[(&str, &str)]) -> String {
    let t = if english { &EN } else { &TR };
    match t.get(key) {
        Some(text) => fill(text, args),
        None => {
            log::error!("metin yok: {key}");
            String::new()
        }
    }
}

/// Anahtarın arayüz dilindeki metni.
pub fn say(key: &str) -> String {
    say_in(english(), key, &[])
}

/// Yer tutuculu metin.
pub fn say_with(key: &str, args: &[(&str, &str)]) -> String {
    say_in(english(), key, args)
}

/// Yardımcının iletisi: İngilizce arayüzde kodundan, yoksa geldiği gibi.
pub fn note(note: &Value, message: &str) -> String {
    note_in(english(), note, message)
}

fn note_in(english: bool, note: &Value, message: &str) -> String {
    let code = note["code"].as_str().unwrap_or("");
    match NOTES_EN.get(code).filter(|_| english) {
        Some(text) => {
            let args: Vec<(&str, &str)> = note["args"]
                .as_object()
                .into_iter()
                .flatten()
                .filter_map(|(k, v)| Some((k.as_str(), v.as_str()?)))
                .collect();
            fill(text, &args)
        }
        None => message.to_string(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn names(text: &str) -> Vec<&str> {
        let mut v: Vec<&str> = text
            .split("{{")
            .skip(1)
            .filter_map(|p| p.split("}}").next())
            .collect();
        v.sort_unstable();
        v
    }

    #[test]
    fn both_languages_have_the_same_keys() {
        let keys = |t: &Table| {
            let mut v: Vec<String> = t.keys().cloned().collect();
            v.sort();
            v
        };
        assert_eq!(keys(&TR), keys(&EN));
        for (k, tr) in TR.iter() {
            assert!(!tr.is_empty() && !EN[k].is_empty(), "{k} boş");
            assert_eq!(names(tr), names(&EN[k]), "{k} yer tutucuları farklı");
        }
    }

    /// Kaynakta istenen her anahtar var, kullanılmayan anahtar yok.
    #[test]
    fn every_key_in_the_source_exists() {
        let sources = [
            include_str!("tray.rs"),
            include_str!("office.rs"),
            include_str!("lib.rs"),
        ];
        let mut used = Vec::new();
        for src in sources {
            for call in ["say(", "say_with("] {
                for part in src.split(call).skip(1) {
                    let rest = part.trim_start();
                    if let Some(key) = rest.strip_prefix('"').and_then(|r| r.split('"').next()) {
                        assert!(TR.contains_key(key), "metin yok: {key}");
                        used.push(key.to_string());
                    }
                }
            }
        }
        for k in TR.keys() {
            assert!(used.contains(k), "{k} kullanılmıyor");
        }
    }

    #[test]
    fn fills_values_and_translates_notes() {
        assert_eq!(
            say_in(true, "tray.sent_today", &[("count", "3")]),
            "Sent today: 3"
        );
        let n = serde_json::json!({"code": "file_exists", "args": {"name": "a.xlsx"}});
        assert!(note_in(true, &n, "ham").contains("a.xlsx"));
        assert_eq!(note_in(false, &n, "ham"), "ham");
        assert_eq!(note_in(true, &Value::Null, "ham"), "ham");
    }
}
