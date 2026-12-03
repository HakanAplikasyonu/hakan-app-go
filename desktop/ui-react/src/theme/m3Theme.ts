import {defineTheme} from '@astryxdesign/core/theme';
import {sharedColors, fontFamilies} from './tokens';

/** Kristal mavi (varsayılan). */
export const m3Theme = defineTheme({
  name: 'hakan-m3',
  tokens: {
    ...sharedColors,
    ...fontFamilies,
    '--color-accent': ['#2448FF', '#2448FF'],
    '--color-on-accent': ['#FFFFFF', '#FFFFFF'],
    '--color-accent-muted': ['#EEF1FF', '#151B45'],
    '--color-text-accent': ['#2448FF', '#93A5FF'],
    '--color-icon-accent': ['#2448FF', '#93A5FF'],
    '--color-info': ['#2448FF', '#93A5FF'],
    '--color-on-info': ['#FFFFFF', '#0A0A0A'],
    '--color-info-muted': ['#EEF1FF', '#151B45'],
    '--color-text-info': ['#2448FF', '#93A5FF'],
    '--color-on-info-muted': ['#102290', '#CFD8FF'],
    '--color-success': ['#0E7A4E', '#4FD39A'],
    '--color-on-success': ['#FFFFFF', '#0A0A0A'],
    '--color-success-muted': ['#E3F4EC', '#0F2A1F'],
    '--color-text-success': ['#0E7A4E', '#4FD39A'],
    '--color-on-success-muted': ['#0E7A4E', '#4FD39A'],
    '--focus-outline-color': ['#2448FF', '#93A5FF'],
  },
});
