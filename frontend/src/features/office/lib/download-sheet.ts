/**
 * Satırları (ilk satır başlık) tek sayfalık Excel dosyası olarak indirir.
 * `xlsx` yalnız indirirken yüklenir.
 */
export async function downloadSheet(
  data: (string | number)[][],
  fileName: string,
  sheetName: string,
) {
  const XLSX = await import("xlsx");
  const ws = XLSX.utils.aoa_to_sheet(data);
  ws["!cols"] = data[0].map((_, i) => ({ wch: i === 0 ? 36 : 16 }));
  const wb = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(wb, ws, sheetName);
  XLSX.writeFile(wb, fileName);
}
