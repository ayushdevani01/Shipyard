import { createRoot } from 'react-dom/client';
import { AuraHome } from './features/aura/home';
import '@fontsource-variable/dm-sans';
import './base.css';
import './features/aura/styles/theme.css';

createRoot(document.getElementById('top')!).render(
  <div className="theme-aura">
    <a className="skip-link" href="#main">Skip to content</a>
    <AuraHome />
  </div>,
);
