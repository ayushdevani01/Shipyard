import { createRoot } from 'react-dom/client'
import { BrowserRouter, HashRouter } from 'react-router'
import './index.css'
import App from './App.tsx'

// Static gallery demos have no server-side route fallback. Workspaces use clean URLs.
const isGallery = import.meta.env.BASE_URL.startsWith('/starters/')
const Router = isGallery ? HashRouter : BrowserRouter

createRoot(document.getElementById('root')!).render(
  <Router basename={isGallery ? undefined : import.meta.env.BASE_URL}>
    <App />
  </Router>,
)
