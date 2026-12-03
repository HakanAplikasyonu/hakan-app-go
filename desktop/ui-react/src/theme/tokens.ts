// HAKAN token'ları (docs/tasarim/tokens) → Astryx renk token'ları. Her değer
// [açık, koyu] çiftidir. Palet değişince yalnızca bu dosya ve tema derlemesi
// (`npm run theme`) değişir.
type LightDark = [string, string];

export const sharedColors = {
  '--color-background-body': ['#F3F3F5', '#0A0A0A'],
  '--color-background-surface': ['#FFFFFF', '#131316'],
  '--color-background-card': ['#FFFFFF', '#131316'],
  '--color-background-popover': ['#FFFFFF', '#1A1A1E'],
  '--color-background-muted': ['#EDEDF1', '#232329'],
  '--color-neutral': ['#EDEDF1', '#232329'],
  '--color-border': ['#E3E3E9', '#26262C'],
  '--color-border-emphasized': ['#8A8A96', '#6E6E7A'],
  '--color-track': ['#8A8A96', '#6E6E7A'],
  '--color-text-primary': ['#0A0A0A', '#F3F3F5'],
  '--color-text-secondary': ['#4A4A55', '#B4B4BE'],
  '--color-icon-primary': ['#0A0A0A', '#F3F3F5'],
  '--color-icon-secondary': ['#4A4A55', '#B4B4BE'],
  '--color-warning': ['#9A5800', '#FFB54D'],
  '--color-on-warning': ['#FFFFFF', '#0A0A0A'],
  '--color-warning-muted': ['#FFF1DC', '#2E2210'],
  '--color-text-warning': ['#9A5800', '#FFB54D'],
  '--color-on-warning-muted': ['#9A5800', '#FFB54D'],
  '--color-error': ['#C0261C', '#FF7A70'],
  '--color-on-error': ['#FFFFFF', '#0A0A0A'],
  '--color-error-muted': ['#FDE7E5', '#331614'],
  '--color-text-error': ['#C0261C', '#FF7A70'],
  '--color-on-error-muted': ['#C0261C', '#FF7A70'],
} satisfies Record<string, LightDark>;

export const fontFamilies = {
  '--font-family-body': "'Inter', system-ui, sans-serif",
  '--font-family-heading': "'Inter Tight', 'Inter', system-ui, sans-serif",
  '--font-family-code': "'JetBrains Mono', ui-monospace, monospace",
};
