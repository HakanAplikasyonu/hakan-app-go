import { Ikon } from '@hakan/mobile-core/ui/ikon';
import { useTheme } from '@hakan/mobile-core/ui/theme';
import { useRouter } from 'expo-router';
import { Pressable } from 'react-native';

/**
 * Başlıktaki Asistan düğmesi (#1167, mobil): sohbeti bu mükellef ve ay
 * bağlamıyla açar; bırakılan dosyalar ve sorular bu mükellefe gider.
 */
export function OpenAsistanButton({ engagement, period, title }: { engagement: string; period?: string; title?: string }) {
  const { colors: c } = useTheme();
  const router = useRouter();
  return (
    <Pressable
      testID="open-asistan"
      accessibilityRole="button"
      accessibilityLabel="Asistan: bu mükellef için dosya gönder ya da sor"
      hitSlop={8}
      onPress={() => router.push({ pathname: '/asistan/[engagement]', params: { engagement, period: period ?? '', title: title ?? '' } })}
      style={({ pressed }) => ({ width: 44, height: 44, alignItems: 'center', justifyContent: 'center', opacity: pressed ? 0.6 : 1 })}>
      <Ikon ad="asistan" boyut={22} renk={c.brandText} />
    </Pressable>
  );
}
