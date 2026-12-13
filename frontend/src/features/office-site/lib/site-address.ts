/** Yerel geliştirme adresi mi (localhost, 127.0.0.1, [::1], *.localhost). */
function isLocalHost(host: string): boolean {
  const h = host.toLowerCase();
  return (
    h === "localhost" ||
    h === "127.0.0.1" ||
    h === "[::1]" ||
    h.endsWith(".localhost")
  );
}

/**
 * Site adresinin yazılan alt alan adıyla hali. Sunucu adresi kayıtlı alt
 * alan adıyla verir (`https://ornek.alan.com` ya da `…/site/ornek`); yazılan
 * ad yerine konur. Sunucunun adresi yerel (localhost) ama uygulama başka bir
 * adreste açıksa, açık olan adres kullanılır: yayındaki ofis localhost
 * görmez.
 */
export function siteAddress(
  serverUrl: string,
  saved: string,
  typed: string,
  origin?: string,
): string {
  const sub = typed.trim() || saved;
  let url: URL;
  try {
    url = new URL(serverUrl);
  } catch {
    return serverUrl;
  }
  if (saved && url.hostname.startsWith(`${saved}.`)) {
    url.hostname = sub + url.hostname.slice(saved.length);
    return url.toString().replace(/\/$/, "");
  }
  const path = url.pathname.replace(/\/site\/[^/]*\/?$/, `/site/${sub}`);
  let base = url.origin;
  if (origin && isLocalHost(url.hostname)) {
    try {
      const o = new URL(origin);
      if (!isLocalHost(o.hostname)) base = o.origin;
    } catch {
      // Geçersiz origin: sunucunun adresi kalır.
    }
  }
  return `${base}${path}`;
}
