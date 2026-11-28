import { Link } from 'react-router'
import { Clock, Instagram, Mail, MapPin, MessageCircle, Phone } from 'lucide-react'
import { FadeUp } from './Reveal'
import { INSTAGRAM_URL, WHATSAPP_URL } from '@/data/products'

// 5.5 Footer — full-bleed night, 1 col mobile / 4 col desktop.
export default function Footer() {
  return (
    <footer className="bg-night text-night-text">
      <div className="mx-auto grid max-w-[1280px] grid-cols-1 gap-12 px-5 py-12 lg:grid-cols-4 lg:gap-10 lg:px-12 lg:py-24">
        <FadeUp y={24}>
          <img src={`${import.meta.env.BASE_URL}wordmark.svg`} alt="Aster & Thread" className="h-7 w-auto brightness-0 invert" />
          <p className="mt-4 max-w-[30ch] text-sm text-night-muted">
            Everyday clothing, quietly elevated. Chosen by hand, sold with care.
          </p>
          <div className="mt-5 flex gap-3">
            <a
              href={INSTAGRAM_URL}
              target="_blank"
              rel="noreferrer"
              aria-label="Instagram"
              className="flex h-10 w-10 items-center justify-center rounded-full border border-night-muted/50 text-night-text transition-colors hover:border-espresso hover:bg-espresso"
            >
              <Instagram size={18} strokeWidth={1.6} />
            </a>
            <a
              href={WHATSAPP_URL}
              target="_blank"
              rel="noreferrer"
              aria-label="WhatsApp"
              className="flex h-10 w-10 items-center justify-center rounded-full border border-night-muted/50 text-night-text transition-colors hover:border-espresso hover:bg-espresso"
            >
              <MessageCircle size={18} strokeWidth={1.6} />
            </a>
          </div>
        </FadeUp>

        <FadeUp y={24} delay={0.08}>
          <h3 className="text-[12px] font-medium uppercase tracking-[0.12em] text-night-muted">Shop</h3>
          <ul className="mt-4 flex flex-col gap-2.5 text-sm">
            {[
              ['Men', '/shop?cat=men'],
              ['Women', '/shop?cat=women'],
              ['Boys', '/shop?cat=boys'],
              ['Girls', '/shop?cat=girls'],
              ['Sale', '/shop?sale=1'],
            ].map(([label, to]) => (
              <li key={label}>
                <Link to={to} className="group relative text-night-text/90 transition-colors hover:text-night-text">
                  {label}
                  <span className="absolute -bottom-0.5 left-0 h-px w-0 bg-camel transition-all duration-250 group-hover:w-full" />
                </Link>
              </li>
            ))}
          </ul>
        </FadeUp>

        <FadeUp y={24} delay={0.16}>
          <h3 className="text-[12px] font-medium uppercase tracking-[0.12em] text-night-muted">Company</h3>
          <ul className="mt-4 flex flex-col gap-2.5 text-sm">
            {[
              ['About', '/about'],
              ['Lookbook', '/lookbook'],
              ['Contact', '/contact'],
              ['Size Guide', '/contact#size-guide'],
            ].map(([label, to]) => (
              <li key={label}>
                <Link to={to} className="group relative text-night-text/90 transition-colors hover:text-night-text">
                  {label}
                  <span className="absolute -bottom-0.5 left-0 h-px w-0 bg-camel transition-all duration-250 group-hover:w-full" />
                </Link>
              </li>
            ))}
          </ul>
        </FadeUp>

        <FadeUp y={24} delay={0.24}>
          <h3 className="text-[12px] font-medium uppercase tracking-[0.12em] text-night-muted">Visit</h3>
          <ul className="mt-4 flex flex-col gap-3 text-sm text-night-text/90">
            <li className="flex items-start gap-2.5">
              <MapPin size={16} strokeWidth={1.6} className="mt-0.5 shrink-0 text-night-muted" />
              14 Willow Lane, Old Town
            </li>
            <li className="flex items-start gap-2.5">
              <Clock size={16} strokeWidth={1.6} className="mt-0.5 shrink-0 text-night-muted" />
              <span>
                Mon–Sat 10:00–20:00
                <br />
                Sun 12:00–18:00
              </span>
            </li>
            <li className="flex items-start gap-2.5">
              <Phone size={16} strokeWidth={1.6} className="mt-0.5 shrink-0 text-night-muted" />
              <a href="tel:+15551201428" className="hover:text-night-text">
                +1 (555) 120-1428
              </a>
            </li>
            <li className="flex items-start gap-2.5">
              <Mail size={16} strokeWidth={1.6} className="mt-0.5 shrink-0 text-night-muted" />
              <a href="mailto:hello@asterandthread.com" className="hover:text-night-text">
                hello@asterandthread.com
              </a>
            </li>
          </ul>
        </FadeUp>
      </div>

      <div className="border-t border-night-text/15">
        <div className="mx-auto flex max-w-[1280px] flex-col gap-1 px-5 py-5 text-xs text-night-muted lg:flex-row lg:items-center lg:justify-between lg:px-12">
          <span>© 2025 Aster &amp; Thread</span>
          <span>Made with care, locally.</span>
        </div>
      </div>
    </footer>
  )
}
