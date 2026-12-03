import '@astryxdesign/core/reset.css';
import '@astryxdesign/core/astryx.css';
import {StrictMode} from 'react';
import {createRoot} from 'react-dom/client';
import {Ayarlar} from './ayarlar/Ayarlar';
import {GorunumSaglayici} from './gorunum';
import {DilSaglayici} from './i18n';
import './stil.css';

const kok = document.getElementById('kok');
if (kok) {
  createRoot(kok).render(
    <StrictMode>
      <DilSaglayici>
        <GorunumSaglayici>
          <Ayarlar />
        </GorunumSaglayici>
      </DilSaglayici>
    </StrictMode>,
  );
}
