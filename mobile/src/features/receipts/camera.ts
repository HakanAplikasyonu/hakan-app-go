/**
 * Fiş kamerasının çekim ayarları (saf; node --test ile denenir). Oğuz'un
 * şikâyeti: "görseli okumuyor". Eskiden çekim 0,7 kaliteyle ve cihazın
 * varsayılan boyutuyla gidiyordu; küçük yazılı fişte rakamlar bozuluyordu.
 *
 * - Kalite 0,92: JPEG izleri rakamları bozmaz, dosya 10 MB sınırının altında kalır.
 * - Boyut: uzun kenarı 2000–3000 px arası olan en büyük çekim boyutu seçilir;
 *   yoksa 3000'den büyüklerin en küçüğü (sunucu 3000 px'e küçültür), o da
 *   yoksa en büyüğü. iOS boyut yerine ön ayar adı verir ("Photo" tam
 *   çözünürlüktür); orada "Photo" seçilir.
 * - Dokunarak odaklama: expo-camera'da nokta odağı yok; dokununca otomatik
 *   odak kısa süre kapatılıp açılır (yeniden odaklanır) ve dokunulan yerde
 *   halka gösterilir.
 */

/** JPEG quality of a receipt photo (camera and gallery). */
export const PHOTO_QUALITY = 0.92;

/** The long edge the server reads best (it scales larger photos down to MAX). */
export const MIN_LONG_EDGE = 2000;
export const MAX_LONG_EDGE = 3000;

/** iOS preset of the full resolution photo. */
export const IOS_PHOTO_PRESET = 'Photo';

/** "4000x3000" → its long edge (4000); null for a preset name. */
export function longEdge(size: string): number | null {
  const m = /^(\d+)x(\d+)$/.exec(size.trim());
  if (!m) return null;
  return Math.max(Number(m[1]), Number(m[2]));
}

/**
 * The picture size to ask the camera for (`CameraView.pictureSize`), from
 * `getAvailablePictureSizesAsync()`; undefined leaves the camera's default.
 */
export function pickPictureSize(sizes: readonly string[] | null | undefined): string | undefined {
  if (!sizes?.length) return undefined;
  if (sizes.includes(IOS_PHOTO_PRESET)) return IOS_PHOTO_PRESET;
  const sized = sizes
    .map((s) => ({ s, edge: longEdge(s) }))
    .filter((x): x is { s: string; edge: number } => x.edge != null)
    .sort((a, b) => a.edge - b.edge);
  if (!sized.length) return undefined;
  const inRange = sized.filter((x) => x.edge >= MIN_LONG_EDGE && x.edge <= MAX_LONG_EDGE);
  if (inRange.length) return inRange[inRange.length - 1].s;
  const above = sized.find((x) => x.edge > MAX_LONG_EDGE);
  if (above) return above.s;
  return sized[sized.length - 1].s;
}

/** How long autofocus stays off after a tap, so the camera focuses again. */
export const REFOCUS_MS = 120;
/** How long the focus ring stays on screen. */
export const FOCUS_RING_MS = 900;

/** A tap on the viewfinder (ms since the last pinch) focuses; a pinch's lift does not. */
export function isFocusTap(msSincePinch: number): boolean {
  return msSincePinch >= 600;
}
