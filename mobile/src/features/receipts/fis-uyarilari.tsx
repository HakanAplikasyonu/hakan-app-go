import { View } from 'react-native';

import { Notice } from '@/components/ui';

import { receiptChecks } from './checks';
import type { ReceiptResult } from './queue';

/**
 * Fiş yapay zekâ kontrolleri: başka biri adına kesilmiş fiş, araçlarda
 * olmayan ya da okunamayan plaka; okuma kontrolleri (okunan tutarlar
 * birbirini tutmuyor). Önizlemede ve fiş ekranında gösterilir.
 */
export function FisUyarilari({ result, withRead = true }: { result: ReceiptResult | null | undefined; withRead?: boolean }) {
  const checks = receiptChecks(result, { withRead });
  if (!checks.length) return null;
  return (
    <View style={{ gap: 8 }}>
      {checks.map((c) => (
        <View key={c.code} testID={`receipt-check-${c.code}`}>
          <Notice>{`${c.text}. ${c.hint}`}</Notice>
        </View>
      ))}
    </View>
  );
}
