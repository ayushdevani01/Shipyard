import { createRoot } from 'react-dom/client';
import { OffdayHome } from './features/offday/home';
import '@fontsource-variable/dm-sans';
import '@fontsource/barlow-condensed/700.css';
import '@fontsource/barlow-condensed/800.css';
import '@fontsource/barlow-condensed/900.css';
import './base.css';
import './features/offday/styles/theme.css';

createRoot(document.getElementById('top')!).render(
  <div className="theme-offday">
    <a className="skip-link" href="#main">Skip to content</a>
    <OffdayHome />
  </div>,
);
