import '@astryxdesign/core/reset.css';
import '@astryxdesign/core/astryx.css';
import {StrictMode} from 'react';
import {createRoot} from 'react-dom/client';
import {DuzenSaglayici} from './duzen';
import {GorunumSaglayici} from './gorunum';
import {DilSaglayici} from './i18n';
import {GezinmeSaglayici} from './kabuk/gezinme';
import {Uygulama} from './kabuk/Uygulama';
import {MerkezSaglayici} from './merkez';
import './stil.css';

const kok = document.getElementById('kok');
if (kok) {
  createRoot(kok).render(
    <StrictMode>
      <DilSaglayici>
        <GorunumSaglayici>
          <MerkezSaglayici>
            <DuzenSaglayici>
              <GezinmeSaglayici>
                <Uygulama />
              </GezinmeSaglayici>
            </DuzenSaglayici>
          </MerkezSaglayici>
        </GorunumSaglayici>
      </DilSaglayici>
    </StrictMode>,
  );
}
