export const SCREENS = [
  ['k1', 'state=setup'], ['k2', 'state=setup-computer'], ['k3', 'state=setup-start', {click: 'Devam et'}],
  ['summary', 'page=summary'], ['summary-dark', 'page=summary&theme=dark'], ['summary-empty', 'page=summary&state=empty'],
  ['transfers', 'page=transfers&state=running', {h: 820}], ['transfers-dark', 'page=transfers&state=running&theme=dark', {h: 820}],
  ['code', 'page=transfers&state=code'],
  ['connections', 'page=connections'], ['connections-dark', 'page=connections&theme=dark'], ['luca', 'page=connections', {click: 'Luca', h: 900}],
  ['documents', 'page=documents', {h: 800}], ['web', 'page=web'], ['settings', 'page=settings', {h: 780}],
  ['guide', 'page=guide', {h: 800}], ['live', 'state=live'],
  ['d-summary', 'draft=summary'], ['d-summary-dark', 'draft=summary&theme=dark'], ['d-empty', 'draft=summary-empty', {h: 560}], ['d-edit', 'draft=summary-edit'],
  ['d-list', 'draft=list'], ['d-list-dark', 'draft=list&theme=dark'], ['d-pick', 'draft=pick'], ['d-preview', 'draft=preview', {h: 740}],
  ['d-progress', 'draft=progress', {h: 840}], ['d-progress-dark', 'draft=progress&theme=dark', {h: 840}], ['d-diff', 'draft=diff', {h: 620}], ['d-done', 'draft=done', {h: 780}], ['d-changed', 'draft=changed', {h: 460}], ['d-web', 'draft=web', {w: 1180, h: 760}],
];
