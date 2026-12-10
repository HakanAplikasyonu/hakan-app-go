/** `/t/{slug}/…` → slug (decoded), otherwise null. */
export function tenantSlugFromPath(pathname: string | null): string | null {
  const match = pathname?.match(/^\/t\/([^/?#]+)/);
  if (!match) return null;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return match[1];
  }
}
