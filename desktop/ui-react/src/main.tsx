import '@astryxdesign/core/reset.css';
import '@astryxdesign/core/astryx.css';
import {StrictMode} from 'react';
import {createRoot} from 'react-dom/client';
import {CanliSaglayici} from './canli/durum';
import {DuzenSaglayici} from './duzen';
import {GorunumSaglayici} from './gorunum';
import {DilSaglayici} from './i18n';
import {GezinmeSaglayici} from './kabuk/gezinme';
import {Uygulama} from './kabuk/Uygulama';
import {LucaKodu} from './luca/LucaKodu';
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
                <CanliSaglayici>
                  <Uygulama />
                  <LucaKodu />
                </CanliSaglayici>
              </GezinmeSaglayici>
            </DuzenSaglayici>
          </MerkezSaglayici>
        </GorunumSaglayici>
      </DilSaglayici>
    </StrictMode>,
  );
}
