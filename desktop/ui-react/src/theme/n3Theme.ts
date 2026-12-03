import {defineTheme} from '@astryxdesign/core/theme';
import {sharedColors, fontFamilies} from './tokens';

/** Yeşil. */
export const n3Theme = defineTheme({
  name: 'hakan-n3',
  tokens: {
    ...sharedColors,
    ...fontFamilies,
    '--color-accent': ['#01FF11', '#01FF11'],
    '--color-on-accent': ['#0A0A0A', '#0A0A0A'],
    '--color-accent-muted': ['#E6FFE8', '#0D2410'],
    '--color-text-accent': ['#067A12', '#01FF11'],
    '--color-icon-accent': ['#067A12', '#01FF11'],
    '--color-info': ['#0A0A0A', '#F3F3F5'],
    '--color-on-info': ['#FFFFFF', '#0A0A0A'],
    '--color-info-muted': ['#EDEDF1', '#232329'],
    '--color-text-info': ['#0A0A0A', '#F3F3F5'],
    '--color-on-info-muted': ['#0A0A0A', '#F3F3F5'],
    '--color-success': ['#067A12', '#01FF11'],
    '--color-on-success': ['#FFFFFF', '#0A0A0A'],
    '--color-success-muted': ['#E6FFE8', '#0D2410'],
    '--color-text-success': ['#067A12', '#01FF11'],
    '--color-on-success-muted': ['#067A12', '#01FF11'],
    '--focus-outline-color': ['#0A0A0A', '#01FF11'],
  },
});
