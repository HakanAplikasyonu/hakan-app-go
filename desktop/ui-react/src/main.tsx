import '@astryxdesign/core/reset.css';
import '@astryxdesign/core/astryx.css';
import {StrictMode} from 'react';
import {createRoot} from 'react-dom/client';
import {LiveGuideProvider} from './live/state';
import {LayoutProvider} from './layout';
import {AppearanceProvider} from './appearance';
import {LanguageProvider} from './i18n';
import {NavigationProvider} from './shell/navigation';
import {App} from './shell/App';
import {LucaCode} from './luca/LucaCode';
import {HubProvider} from './hub';
import {adoptLegacyStore} from './storage';
import './styles.css';

adoptLegacyStore();

const root = document.getElementById('root');
if (root) {
  createRoot(root).render(
    <StrictMode>
      <LanguageProvider>
        <AppearanceProvider>
          <HubProvider>
            <LayoutProvider>
              <NavigationProvider>
                <LiveGuideProvider>
                  <App />
                  <LucaCode />
                </LiveGuideProvider>
              </NavigationProvider>
            </LayoutProvider>
          </HubProvider>
        </AppearanceProvider>
      </LanguageProvider>
    </StrictMode>,
  );
}
