import { useLocalSearchParams } from 'expo-router';

import { AsistanScreen } from '@/features/asistan/asistan-screen';
import { isPeriod } from '@/features/month/format';

/**
 * Asistan, bir mükellefin ekranından (#1167, mobil): aynı sohbet, ama
 * yüklenen dosyalar ve sorular bu mükellef ve ay bağlamıyla gider.
 */
export default function AsistanForEngagement() {
  const { engagement, period, title } = useLocalSearchParams<{ engagement: string; period?: string; title?: string }>();
  return <AsistanScreen ctx={{ engagementUuid: engagement, period: isPeriod(period) ? period : undefined, title }} showTitle={false} />;
}
