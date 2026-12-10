/**
 * Mükellef sekmeleri arası geçiş (#576): başlık, sekme çubuğu ve dönem
 * şeridi yerinde kalır; içerik alanında yalnız ince bir ilerleme çizgisi
 * görünür. Tam sayfa iskelet her sekme geçişinde yanıp sönüyordu.
 */
export default function Loading() {
  return (
    <div
      className="min-h-64"
      aria-busy="true"
      aria-live="polite"
      data-testid="engagement-tab-loading"
    >
      <span className="sr-only">Yükleniyor…</span>
      <div className="bg-surface-2 h-0.5 w-full overflow-hidden rounded-full">
        <div className="bg-brand h-full w-1/3 animate-pulse rounded-full" />
      </div>
    </div>
  );
}
