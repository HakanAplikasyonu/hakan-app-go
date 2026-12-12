/** Mevzuat paylaşım metni (#1167): WhatsApp ve kopyala aynı metni kullanır. */

export type ShareablePost = {
  title: string;
  note: string;
  url: string;
};

/** Not çok uzunsa kısaltılır: mesaj bir bakışta okunmalı. */
export const SHARE_NOTE_MAX = 600;

function clip(text: string, max: number): string {
  const t = text.trim();
  if (t.length <= max) return t;
  const cut = t.slice(0, max);
  const space = cut.lastIndexOf(" ");
  return `${(space > max * 0.6 ? cut.slice(0, space) : cut).trimEnd()}…`;
}

/** Tek paylaşım: başlık (kalın), not, bağlantı, ofis adı. */
export function shareText(post: ShareablePost, office: string): string {
  const parts = [`*${post.title.trim()}*`];
  const note = clip(post.note, SHARE_NOTE_MAX);
  if (note) parts.push(note);
  parts.push(post.url);
  if (office.trim()) parts.push(`— ${office.trim()}`);
  return parts.join("\n\n");
}

/** Toplu paylaşım: başlık satırı, her madde bir satır ve bağlantısı. */
export function bulkShareText(
  posts: ShareablePost[],
  office: string,
  heading: string,
): string {
  const lines = [`*${heading}*`, ""];
  posts.forEach((p, i) => {
    lines.push(`${i + 1}. ${p.title.trim()}`);
    lines.push(p.url);
    lines.push("");
  });
  if (office.trim()) lines.push(`— ${office.trim()}`);
  return lines.join("\n").trimEnd();
}

/** WhatsApp paylaşım bağlantısı (alıcıyı kullanıcı seçer). */
export function whatsappHref(text: string): string {
  return `https://wa.me/?text=${encodeURIComponent(text)}`;
}

/** Herkese açık mevzuat sayfası. */
export function publicPostPath(officeSlug: string, postUuid: string): string {
  return `/mevzuat/${encodeURIComponent(officeSlug)}/${encodeURIComponent(postUuid)}`;
}
