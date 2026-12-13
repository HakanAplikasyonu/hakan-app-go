import { Image, type ImageSource } from 'expo-image';
import { useState } from 'react';
import { Pressable, StyleSheet, View, type ViewStyle } from 'react-native';
import { Gesture, GestureDetector } from 'react-native-gesture-handler';
import Animated, { useAnimatedStyle, useSharedValue, withTiming } from 'react-native-reanimated';

import { Text } from '@/components/ui';
import { useColors } from '@/core/theme';

const MAX = 5;

/**
 * Fiş / Z raporu fotoğrafı (#1167, web'deki belge görüntüleyicinin eşi):
 * iki parmakla yakınlaştırılır, yakınken parmakla kaydırılır, çift
 * dokunuş 2,5× / geri; "Döndür" 90° çevirir. iOS ve Android'de aynı
 * (gesture-handler + reanimated; yeni yerel bağımlılık yok).
 */
export function ZoomableImage({
  source,
  style,
  testID,
  label = 'Fiş görseli',
}: {
  source: ImageSource;
  style?: ViewStyle;
  testID?: string;
  label?: string;
}) {
  const c = useColors();
  const [rotation, setRotation] = useState(0);
  const scale = useSharedValue(1);
  const saved = useSharedValue(1);
  const tx = useSharedValue(0);
  const ty = useSharedValue(0);
  const sx = useSharedValue(0);
  const sy = useSharedValue(0);

  const reset = () => {
    'worklet';
    scale.set(withTiming(1));
    saved.set(1);
    tx.set(withTiming(0));
    ty.set(withTiming(0));
    sx.set(0);
    sy.set(0);
  };

  const pinch = Gesture.Pinch()
    .onUpdate((e) => {
      scale.set(Math.min(MAX, Math.max(1, saved.get() * e.scale)));
    })
    .onEnd(() => {
      saved.set(scale.get());
      if (scale.get() <= 1.01) reset();
    });

  // Yakın değilken kaydırma ekranın kaydırmasına kalır: el hareketi ancak
  // görsel büyütülmüşse başlar.
  const pan = Gesture.Pan()
    .manualActivation(true)
    .onTouchesMove((_e, state) => {
      if (saved.get() > 1) state.activate();
      else state.fail();
    })
    .onUpdate((e) => {
      tx.set(sx.get() + e.translationX);
      ty.set(sy.get() + e.translationY);
    })
    .onEnd(() => {
      sx.set(tx.get());
      sy.set(ty.get());
    });

  const doubleTap = Gesture.Tap()
    .numberOfTaps(2)
    .onEnd(() => {
      if (saved.get() > 1) {
        reset();
      } else {
        scale.set(withTiming(2.5));
        saved.set(2.5);
      }
    });

  const gesture = Gesture.Simultaneous(pinch, Gesture.Exclusive(doubleTap, pan));

  const animated = useAnimatedStyle(() => ({
    transform: [{ translateX: tx.get() }, { translateY: ty.get() }, { scale: scale.get() }],
  }));

  return (
    <View style={[styles.frame, { backgroundColor: c.border }, style]} testID={testID}>
      <GestureDetector gesture={gesture}>
        <Animated.View style={[StyleSheet.absoluteFill, animated]} accessible accessibilityLabel={`${label}. Yakınlaştırmak için iki parmağınızla açın ya da çift dokunun.`}>
          <Image source={source} style={[StyleSheet.absoluteFill, { transform: [{ rotate: `${rotation}deg` }] }]} contentFit="contain" transition={150} />
        </Animated.View>
      </GestureDetector>
      <View style={styles.tools} pointerEvents="box-none">
        <ToolButton label="Döndür" onPress={() => setRotation((r) => (r + 90) % 360)} testID="record-photo-rotate" />
        <ToolButton label="Sığdır" onPress={() => reset()} testID="record-photo-fit" />
      </View>
    </View>
  );
}

function ToolButton({ label, onPress, testID }: { label: string; onPress: () => void; testID: string }) {
  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={label}
      onPress={onPress}
      hitSlop={6}
      style={({ pressed }) => [styles.tool, { opacity: pressed ? 0.7 : 1 }]}>
      <Text variant="caption" style={{ color: '#FFFFFF', fontWeight: '600' }}>
        {label}
      </Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  frame: { width: '100%', aspectRatio: 3 / 4, borderRadius: 16, overflow: 'hidden' },
  tools: { position: 'absolute', right: 8, bottom: 8, flexDirection: 'row', gap: 8 },
  tool: { minHeight: 44, minWidth: 64, paddingHorizontal: 12, borderRadius: 22, backgroundColor: 'rgba(0,0,0,0.6)', alignItems: 'center', justifyContent: 'center' },
});
