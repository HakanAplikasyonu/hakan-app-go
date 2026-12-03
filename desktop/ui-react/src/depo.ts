// Yalnızca bu bilgisayarda duran küçük kayıtlar. Anahtarlar eski arayüzle
// aynıdır; depo kapalıysa uygulama varsayılanla çalışır.
export function depoOku<T>(anahtar: string, varsayilan: T): T {
  try {
    const v = localStorage.getItem(anahtar);
    return v === null ? varsayilan : (JSON.parse(v) as T);
  } catch {
    return varsayilan;
  }
}

export function depoYaz(anahtar: string, deger: unknown) {
  try {
    localStorage.setItem(anahtar, JSON.stringify(deger));
  } catch {
    // Depo kapalı.
  }
}
