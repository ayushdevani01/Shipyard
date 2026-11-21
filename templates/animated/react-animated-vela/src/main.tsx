import { createRoot } from 'react-dom/client';
import { VelaHome } from './features/vela/home';
import './base.css';
import './features/vela/styles/theme.css';

createRoot(document.getElementById('top')!).render(
  <div className="theme-vela">
    <VelaHome />
  </div>,
);
