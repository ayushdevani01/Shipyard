import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { AnimatePresence, motion } from 'framer-motion'
import { Instagram, MessageCircle, Minus, Plus, X } from 'lucide-react'
import { useStore } from '@/hooks/useStore'
import { getProduct, INSTAGRAM_URL, WHATSAPP_URL } from '@/data/products'
import { EASE_IN_OUT } from './Reveal'

// Bag sheet: bottom sheet on mobile, right-side drawer on desktop (§6).
export default function BagDrawer() {
  const { bag, bagOpen, closeBag, setBagQty, removeFromBag } = useStore()
  const [isDesktop, setIsDesktop] = useState(false)

  useEffect(() => {
    const mq = window.matchMedia('(min-width: 1024px)')
    const update = () => setIsDesktop(mq.matches)
    update()
    mq.addEventListener('change', update)
    return () => mq.removeEventListener('change', update)
  }, [])

  useEffect(() => {
    if (!bagOpen) return
    const prev = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.body.style.overflow = prev
    }
  }, [bagOpen])

  const total = bag.reduce((sum, i) => sum + (getProduct(i.productId)?.price ?? 0) * i.qty, 0)

  return (
    <AnimatePresence>
      {bagOpen && (
        <>
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.25 }}
            className="fixed inset-0 z-[85] bg-night/45"
            onClick={closeBag}
          />
          <motion.aside
            initial={isDesktop ? { x: '100%' } : { y: '100%' }}
            animate={{ x: 0, y: 0 }}
            exit={isDesktop ? { x: '100%' } : { y: '100%' }}
            transition={{ duration: 0.35, ease: EASE_IN_OUT }}
            className="fixed inset-x-0 bottom-0 z-[90] flex max-h-[85dvh] flex-col rounded-t-lg bg-surface lg:inset-y-0 lg:left-auto lg:right-0 lg:h-full lg:max-h-none lg:w-[420px] lg:rounded-none"
            role="dialog"
            aria-label="Shopping bag"
          >
            <div className="mx-auto mt-2 h-1 w-8 rounded-full bg-hairline lg:hidden" aria-hidden />
            <div className="flex items-center justify-between border-b border-hairline px-5 py-4">
              <h2 className="font-display text-2xl text-ink">Your bag</h2>
              <button onClick={closeBag} aria-label="Close bag" className="flex h-11 w-11 items-center justify-center text-ink">
                <X size={22} strokeWidth={1.6} />
              </button>
            </div>

            <div className="flex-1 overflow-y-auto px-5 py-4">
              {bag.length === 0 ? (
                <div className="flex h-full flex-col items-center justify-center gap-3 text-center">
                  <p className="font-display text-xl italic text-ink">Your bag is empty, for now.</p>
                  <p className="max-w-[28ch] text-sm text-muted">
                    Heart the pieces you love, or add them here to order in one DM.
                  </p>
                  <Link
                    to="/shop"
                    onClick={closeBag}
                    className="mt-2 flex h-12 items-center rounded-[2px] bg-espresso px-7 text-[13px] font-medium uppercase tracking-[0.1em] text-ivory transition-colors hover:bg-ink"
                  >
                    Browse the shop
                  </Link>
                </div>
              ) : (
                <ul className="flex flex-col divide-y divide-hairline">
                  {bag.map((item) => {
                    const p = getProduct(item.productId)
                    if (!p) return null
                    return (
                      <li key={`${item.productId}-${item.size ?? ''}`} className="flex gap-4 py-4">
                        <Link to={`/product/${p.id}`} onClick={closeBag} className="aspect-[3/4] w-20 shrink-0 overflow-hidden rounded-[2px]">
                          <img src={p.image} alt={p.name} className="h-full w-full object-cover" loading="lazy" />
                        </Link>
                        <div className="flex min-w-0 flex-1 flex-col">
                          <div className="flex items-start justify-between gap-2">
                            <div>
                              <p className="truncate text-[15px] font-medium text-ink">{p.name}</p>
                              <p className="mt-0.5 text-xs text-muted">{item.size ? `Size ${item.size}` : 'One size'}</p>
                            </div>
                            <p className="tabular text-[13px] font-medium text-ink">${p.price * item.qty}</p>
                          </div>
                          <div className="mt-auto flex items-center justify-between pt-2">
                            <div className="flex items-center rounded-[2px] border border-hairline">
                              <button
                                aria-label="Decrease quantity"
                                onClick={() => setBagQty(item.productId, item.size, item.qty - 1)}
                                className="flex h-9 w-9 items-center justify-center text-ink"
                              >
                                <Minus size={14} />
                              </button>
                              <span className="tabular w-6 text-center text-[13px] font-medium">{item.qty}</span>
                              <button
                                aria-label="Increase quantity"
                                onClick={() => setBagQty(item.productId, item.size, item.qty + 1)}
                                className="flex h-9 w-9 items-center justify-center text-ink"
                              >
                                <Plus size={14} />
                              </button>
                            </div>
                            <button
                              onClick={() => removeFromBag(item.productId, item.size)}
                              className="text-xs text-muted underline underline-offset-4 hover:text-sale"
                            >
                              Remove
                            </button>
                          </div>
                        </div>
                      </li>
                    )
                  })}
                </ul>
              )}
            </div>

            {bag.length > 0 && (
              <div className="border-t border-hairline px-5 py-4 pb-[calc(1rem+env(safe-area-inset-bottom))]">
                <div className="mb-3 flex items-center justify-between text-sm">
                  <span className="text-muted">Subtotal</span>
                  <span className="tabular font-medium text-ink">${total}</span>
                </div>
                <a
                  href={INSTAGRAM_URL}
                  target="_blank"
                  rel="noreferrer"
                  className="flex h-[52px] w-full items-center justify-center gap-2 rounded-[2px] bg-espresso text-[13px] font-medium uppercase tracking-[0.1em] text-ivory transition-colors hover:bg-ink"
                >
                  <Instagram size={18} strokeWidth={1.6} /> Order via Instagram DM
                </a>
                <a
                  href={WHATSAPP_URL}
                  target="_blank"
                  rel="noreferrer"
                  className="mt-2 flex h-[52px] w-full items-center justify-center gap-2 rounded-[2px] border border-ink text-[13px] font-medium uppercase tracking-[0.1em] text-ink transition-colors hover:bg-ink hover:text-ivory"
                >
                  <MessageCircle size={18} strokeWidth={1.6} /> Order via WhatsApp
                </a>
                <p className="mt-3 text-center text-[11px] text-muted">
                  Send us your bag — we confirm sizes and delivery in the chat.
                </p>
              </div>
            )}
          </motion.aside>
        </>
      )}
    </AnimatePresence>
  )
}
