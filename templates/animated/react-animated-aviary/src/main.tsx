import { createRoot } from 'react-dom/client';
import { AviaryHome } from './features/aviary/home';
import '@fontsource-variable/plus-jakarta-sans';
import '@fontsource-variable/newsreader';
import './base.css';
import './features/aviary/styles/theme.css';

createRoot(document.getElementById('top')!).render(
  <div className="theme-aviary">
    <AviaryHome />
  </div>,
);
