import { useEffect, useRef, useState } from 'react'
import { Link, NavLink } from 'react-router'
import { AnimatePresence, motion } from 'framer-motion'
import { ChevronDown, Heart, Instagram, Menu, Phone, Search, ShoppingBag, X } from 'lucide-react'
import { useStore } from '@/hooks/useStore'
import { EASE_IN_OUT, EASE_OUT } from './Reveal'
import { INSTAGRAM_URL, categoryCounts, categoryLabels, type Category } from '@/data/products'

const NAV_LINKS = [
  { to: '/lookbook', label: 'Lookbook' },
  { to: '/about', label: 'About' },
  { to: '/contact', label: 'Contact' },
]

const CATEGORIES: Category[] = ['men', 'women', 'boys', 'girls']

const CAT_TILE_IMG: Record<Category, string> = {
  men: `${import.meta.env.BASE_URL}cat-men.jpg`,
  women: `${import.meta.env.BASE_URL}cat-women.jpg`,
  boys: `${import.meta.env.BASE_URL}cat-boys.jpg`,
  girls: `${import.meta.env.BASE_URL}cat-girls.jpg`,
}

const CAT_SUBLINKS: Record<Category, string[]> = {
  men: ['New in', 'Coats & jackets', 'Shirts', 'Trousers'],
  women: ['New in', 'Dresses', 'Knitwear', 'Coats'],
  boys: ['New in', 'Denim', 'Trousers', 'Sets'],
  girls: ['New in', 'Dresses', 'Knitwear', 'Sets'],
}

function BagButton({ className = '' }: { className?: string }) {
  const { bagCount, openBag } = useStore()
  return (
    <button
      onClick={openBag}
      aria-label={`Open bag, ${bagCount} items`}
      className={`relative flex h-11 w-11 items-center justify-center text-ink transition-transform active:scale-95 ${className}`}
    >
      <ShoppingBag size={22} strokeWidth={1.6} />
      <AnimatePresence>
        {bagCount > 0 && (
          <motion.span
            key={bagCount}
            initial={{ scale: 1.3 }}
            animate={{ scale: 1 }}
            exit={{ scale: 0 }}
            className="tabular absolute right-0.5 top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-espresso px-1 text-[10px] font-medium text-ivory"
          >
            {bagCount}
          </motion.span>
        )}
      </AnimatePresence>
    </button>
  )
}

/** Full-screen mobile menu drawer (5.2). */
function MobileDrawer({ open, onClose }: { open: boolean; onClose: () => void }) {
  useEffect(() => {
    if (!open) return
    const prev = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.body.style.overflow = prev
    }
  }, [open])

  const linkVariants = {
    hidden: { opacity: 0, x: -24 },
    show: (i: number) => ({ opacity: 1, x: 0, transition: { delay: 0.12 + i * 0.06, duration: 0.45, ease: EASE_OUT } }),
  }

  const links = [
    { to: '/shop', label: 'Shop' },
    { to: '/shop', label: 'Collections' },
    ...NAV_LINKS,
  ]

  return (
    <AnimatePresence>
      {open && (
        <>
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.3 }}
            className="fixed inset-0 z-[70] bg-night/40 lg:hidden"
            onClick={onClose}
          />
          <motion.div
            initial={{ x: '-100%' }}
            animate={{ x: 0 }}
            exit={{ x: '-100%' }}
            transition={{ duration: 0.4, ease: EASE_IN_OUT }}
            className="fixed inset-y-0 left-0 z-[80] flex h-[100dvh] w-full flex-col bg-ivory lg:hidden"
            role="dialog"
            aria-label="Menu"
          >
            <div className="flex h-14 items-center justify-between border-b border-hairline px-5">
              <img src={`${import.meta.env.BASE_URL}wordmark.svg`} alt="Aster & Thread" className="h-5 w-auto" />
              <button onClick={onClose} aria-label="Close menu" className="flex h-11 w-11 items-center justify-center text-ink">
                <X size={24} strokeWidth={1.6} />
              </button>
            </div>
            <nav className="flex-1 overflow-y-auto px-5 py-8">
              <ul className="flex flex-col gap-6">
                {links.map((l, i) => (
                  <motion.li key={l.label + i} custom={i} variants={linkVariants} initial="hidden" animate="show">
                    <NavLink to={l.to} onClick={onClose} className="font-display text-[30px] font-medium leading-none text-ink">
                      {l.label}
                    </NavLink>
                    {l.label === 'Shop' && (
                      <div className="mt-3 flex flex-wrap gap-x-5 gap-y-2 pl-4">
                        {CATEGORIES.map((c) => (
                          <Link
                            key={c}
                            to={`/shop?cat=${c}`}
                            onClick={onClose}
                            className="text-sm text-muted transition-colors hover:text-espresso"
                          >
                            {categoryLabels[c]}
                          </Link>
                        ))}
                      </div>
                    )}
                  </motion.li>
                ))}
              </ul>
            </nav>
            <div className="border-t border-hairline px-5 py-6">
              <a
                href={INSTAGRAM_URL}
                target="_blank"
                rel="noreferrer"
                className="flex items-center gap-2 text-sm text-ink transition-colors hover:text-espresso"
              >
                <Instagram size={18} strokeWidth={1.6} /> Follow @aster.and.thread
              </a>
              <a href="tel:+15551201428" className="mt-2 flex items-center gap-2 text-sm text-muted">
                <Phone size={16} strokeWidth={1.6} /> +1 (555) 120-1428
              </a>
              <a
                href={INSTAGRAM_URL}
                target="_blank"
                rel="noreferrer"
                className="mt-4 flex h-12 w-full items-center justify-center rounded-[2px] bg-espresso text-[13px] font-medium uppercase tracking-[0.1em] text-ivory transition-colors hover:bg-ink"
              >
                Order via Instagram
              </a>
            </div>
          </motion.div>
        </>
      )}
    </AnimatePresence>
  )
}

/** Search overlay — expands below the header (5.3). */
function SearchOverlay({ open, onClose }: { open: boolean; onClose: () => void }) {
  const inputRef = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (open) setTimeout(() => inputRef.current?.focus(), 250)
  }, [open])
  return (
    <AnimatePresence>
      {open && (
        <>
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.25 }}
            className="fixed inset-0 z-[65] bg-night/40"
            onClick={onClose}
          />
          <motion.div
            initial={{ y: -24, opacity: 0 }}
            animate={{ y: 0, opacity: 1 }}
            exit={{ y: -24, opacity: 0 }}
            transition={{ duration: 0.3, ease: EASE_OUT }}
            className="fixed inset-x-0 top-0 z-[70] border-b border-hairline bg-surface px-5 py-8 lg:px-12"
          >
            <div className="mx-auto flex max-w-3xl items-center gap-4">
              <Search size={22} strokeWidth={1.6} className="shrink-0 text-muted" />
              <input
                ref={inputRef}
                type="search"
                placeholder="Search linen shirts…"
                className="w-full bg-transparent font-display text-[24px] italic text-ink placeholder:text-muted focus:outline-none lg:text-[28px]"
              />
              <button onClick={onClose} aria-label="Close search" className="flex h-11 w-11 shrink-0 items-center justify-center text-ink">
                <X size={22} strokeWidth={1.6} />
              </button>
            </div>
            <div className="mx-auto mt-4 flex max-w-3xl flex-wrap gap-2">
              {['Linen', 'Camel coat', 'Kids', 'Knitwear', 'Sale'].map((t) => (
                <Link
                  key={t}
                  to={`/shop?q=${encodeURIComponent(t)}`}
                  onClick={onClose}
                  className="rounded-full border border-hairline bg-ivory px-3 py-1.5 text-xs font-medium text-ink transition-colors hover:border-camel"
                >
                  {t}
                </Link>
              ))}
            </div>
          </motion.div>
        </>
      )}
    </AnimatePresence>
  )
}

/** Desktop mega dropdown for Shop (5.3). */
function MegaMenu({ open }: { open: boolean }) {
  return (
    <AnimatePresence>
      {open && (
        <motion.div
          initial={{ opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: 12 }}
          transition={{ duration: 0.25, ease: EASE_OUT }}
          className="absolute inset-x-0 top-full border-b border-hairline bg-surface shadow-lift"
        >
          <div className="mx-auto grid max-w-[1280px] grid-cols-4 gap-8 px-12 py-10">
            {CATEGORIES.map((c) => (
              <div key={c}>
                <Link to={`/shop?cat=${c}`} className="group block overflow-hidden rounded-[2px]">
                  <div className="aspect-[3/4] overflow-hidden">
                    <img
                      src={CAT_TILE_IMG[c]}
                      alt={categoryLabels[c]}
                      loading="lazy"
                      className="h-full w-full object-cover transition-transform duration-700 ease-ease-out-soft group-hover:scale-[1.04]"
                    />
                  </div>
                </Link>
                <Link
                  to={`/shop?cat=${c}`}
                  className="mt-3 block text-[13px] font-medium uppercase tracking-[0.1em] text-ink hover:text-espresso"
                >
                  {categoryLabels[c]}
                  <span className="ml-2 normal-case tracking-normal text-muted">{categoryCounts[c]} pieces</span>
                </Link>
                <ul className="mt-2 flex flex-col gap-1.5">
                  {CAT_SUBLINKS[c].map((s) => (
                    <li key={s}>
                      <Link to={`/shop?cat=${c}`} className="text-[13px] text-muted transition-colors hover:text-espresso">
                        {s}
                      </Link>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  )
}

/**
 * Shared site header — mobile sticky 56px (5.2) + desktop 80px/64px (5.3).
 * Sticky in normal flow; pages never compensate for nav height.
 */
export default function Navbar() {
  const [menuOpen, setMenuOpen] = useState(false)
  const [searchOpen, setSearchOpen] = useState(false)
  const [shopOpen, setShopOpen] = useState(false)
  const [scrolled, setScrolled] = useState(false)
  const [hidden, setHidden] = useState(false)
  const lastY = useRef(0)
  const { wishlistCount } = useStore()

  useEffect(() => {
    const onScroll = () => {
      const y = window.scrollY
      setScrolled(y > 8)
      // hide on scroll down (mobile), always show when scrolling up / near top
      if (y > 240 && y > lastY.current + 4) setHidden(true)
      else if (y < lastY.current - 4 || y < 120) setHidden(false)
      lastY.current = y
    }
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => window.removeEventListener('scroll', onScroll)
  }, [])

  const condensed = scrolled

  return (
    <>
      <header
        className={`sticky top-0 z-50 border-b bg-surface/90 backdrop-blur-[12px] transition-transform duration-300 lg:!translate-y-0 ${
          scrolled ? 'border-hairline' : 'border-transparent'
        } ${hidden ? '-translate-y-full' : 'translate-y-0'}`}
      >
        {/* Mobile bar (5.2) */}
        <div className="relative flex h-14 items-center justify-between px-3 lg:hidden">
          <button
            onClick={() => setMenuOpen(true)}
            aria-label="Open menu"
            className="flex h-11 w-11 items-center justify-center text-ink transition-transform active:scale-95"
          >
            <Menu size={24} strokeWidth={1.6} />
          </button>
          <Link to="/" aria-label="Aster & Thread — home" className="absolute left-1/2 -translate-x-1/2">
            <img src={`${import.meta.env.BASE_URL}wordmark.svg`} alt="Aster & Thread" className="h-5 w-auto" />
          </Link>
          <div className="flex items-center">
            <button
              onClick={() => setSearchOpen(true)}
              aria-label="Search"
              className="flex h-11 w-11 items-center justify-center text-ink transition-transform active:scale-95"
            >
              <Search size={22} strokeWidth={1.6} />
            </button>
            <BagButton />
          </div>
        </div>

        {/* Desktop bar (5.3) */}
        <div
          className={`relative mx-auto hidden max-w-[1280px] items-center justify-between px-12 transition-[height] duration-300 lg:flex ${
            condensed ? 'h-16' : 'h-20'
          }`}
          onMouseLeave={() => setShopOpen(false)}
        >
          <Link to="/" aria-label="Aster & Thread — home">
            <img src={`${import.meta.env.BASE_URL}wordmark.svg`} alt="Aster & Thread" className="h-6 w-auto" />
          </Link>
          <nav className="flex items-center gap-8">
            <div onMouseEnter={() => setShopOpen(true)}>
              <NavLink
                to="/shop"
                className={({ isActive }) =>
                  `flex h-11 items-center gap-1 text-[13px] font-medium uppercase tracking-[0.1em] transition-colors ${
                    isActive || shopOpen ? 'text-espresso' : 'text-ink hover:text-espresso'
                  }`
                }
              >
                Shop <ChevronDown size={14} className={`transition-transform duration-250 ${shopOpen ? 'rotate-180' : ''}`} />
              </NavLink>
            </div>
            <NavLink
              to="/shop?sort=new"
              className="flex h-11 items-center text-[13px] font-medium uppercase tracking-[0.1em] text-ink transition-colors hover:text-espresso"
            >
              Collections
            </NavLink>
            {NAV_LINKS.map((l) => (
              <NavLink
                key={l.to}
                to={l.to}
                className={({ isActive }) =>
                  `group relative flex h-11 items-center text-[13px] font-medium uppercase tracking-[0.1em] transition-colors ${
                    isActive ? 'text-espresso' : 'text-ink hover:text-espresso'
                  }`
                }
              >
                {l.label}
                <span className="absolute bottom-2 left-0 h-px w-0 bg-camel transition-all duration-250 group-hover:w-full" />
              </NavLink>
            ))}
          </nav>
          <div className="flex items-center gap-1">
            <button
              onClick={() => setSearchOpen(true)}
              aria-label="Search"
              className="flex h-11 w-11 items-center justify-center text-ink transition-colors hover:text-espresso"
            >
              <Search size={20} strokeWidth={1.6} />
            </button>
            <Link
              to="/shop?view=wishlist"
              aria-label={`Wishlist, ${wishlistCount} items`}
              className="relative flex h-11 w-11 items-center justify-center text-ink transition-colors hover:text-espresso"
            >
              <Heart size={20} strokeWidth={1.6} />
              {wishlistCount > 0 && (
                <span className="tabular absolute right-1 top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-espresso px-1 text-[10px] font-medium text-ivory">
                  {wishlistCount}
                </span>
              )}
            </Link>
            <BagButton />
          </div>
          <MegaMenu open={shopOpen} />
        </div>
      </header>

      <MobileDrawer open={menuOpen} onClose={() => setMenuOpen(false)} />
      <SearchOverlay open={searchOpen} onClose={() => setSearchOpen(false)} />
    </>
  )
}
