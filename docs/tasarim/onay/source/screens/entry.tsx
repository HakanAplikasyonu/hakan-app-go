// ?page=… bugünkü uygulamanın ekranını uydurma veriyle, ?draft=… yeni ekranı açar.
import {installFake} from './fake';

const q = new URLSearchParams(location.search);
localStorage.setItem('hakan.mode', q.get('theme') ?? 'light');
localStorage.setItem('hakan.palette', 'm3');
localStorage.setItem('hakan.language', 'tr');
installFake(q.get('state') ?? 'normal', q.get('page') ?? 'summary');
if (q.has('draft')) void import('./drafts');
else void import('@ui/main');
