import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { AnimatePresence, motion } from 'framer-motion'
import { Heart, X } from 'lucide-react'
import type { Product } from '@/data/products'
import { categoryLabels } from '@/data/products'
import { useStore } from '@/hooks/useStore'
import { EASE_IN_OUT, EASE_OUT } from './Reveal'

function Price({ product, className = '' }: { product: Product; className?: string }) {
  if (product.compareAtPrice) {
    return (
      <p className={`tabular text-[13px] font-medium ${className}`}>
        <span className="mr-2 text-muted line-through">${product.compareAtPrice}</span>
        <span className="text-sale">${product.price}</span>
      </p>
    )
  }
  return <p className={`tabular text-[13px] font-medium text-ink ${className}`}>${product.price}</p>
}

function BadgePill({ badge }: { badge: NonNullable<Product['badge']> }) {
  if (badge === 'Sale') {
    return (
      <span className="rounded-full bg-sale px-2.5 py-1 text-[10px] font-medium uppercase tracking-[0.08em] text-ivory">
        Sale
      </span>
    )
  }
  // New + Bestseller: camel text on ivory pill
  return (
    <span className="rounded-full bg-ivory/95 px-2.5 py-1 text-[10px] font-medium uppercase tracking-[0.08em] text-camel">
      {badge}
    </span>
  )
}

function WishlistHeart({ productId, className = '' }: { productId: string; className?: string }) {
  const { isWishlisted, toggleWishlist } = useStore()
  const active = isWishlisted(productId)
  return (
    <motion.button
      whileTap={{ scale: 0.85 }}
      onClick={(e) => {
        e.preventDefault()
        e.stopPropagation()
        toggleWishlist(productId)
      }}
      aria-label={active ? 'Remove from wishlist' : 'Add to wishlist'}
      aria-pressed={active}
      className={`flex h-10 w-10 items-center justify-center rounded-full bg-white/85 backdrop-blur-sm transition-colors ${className}`}
    >
      <motion.span
        key={String(active)}
        initial={{ scale: active ? 1.25 : 1 }}
        animate={{ scale: 1 }}
        transition={{ duration: 0.25, ease: EASE_OUT }}
        className="flex"
      >
        <Heart
          size={20}
          strokeWidth={1.6}
          className={active ? 'fill-espresso stroke-espresso' : 'stroke-ink'}
        />
      </motion.span>
    </motion.button>
  )
}

/** Desktop quick-view modal (home.md §5 interactions). */
function QuickView({ product, onClose }: { product: Product; onClose: () => void }) {
  const { addToBag } = useStore()
  const navigate = useNavigate()
  const [size, setSize] = useState<string | undefined>(product.sizes[0])
  return (
    <motion.div
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      exit={{ opacity: 0 }}
      transition={{ duration: 0.25 }}
      className="fixed inset-0 z-[90] flex items-center justify-center bg-night/45 p-4"
      onClick={onClose}
    >
      <motion.div
        initial={{ scale: 0.96, opacity: 0 }}
        animate={{ scale: 1, opacity: 1 }}
        exit={{ scale: 0.96, opacity: 0 }}
        transition={{ duration: 0.35, ease: EASE_IN_OUT }}
        className="grid w-full max-w-2xl grid-cols-1 overflow-hidden rounded-[2px] bg-surface sm:grid-cols-2"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-label={`Quick view — ${product.name}`}
      >
        <div className="aspect-[3/4] max-h-[320px] sm:max-h-none">
          <img src={product.image} alt={product.name} className="h-full w-full object-cover" />
        </div>
        <div className="flex flex-col p-6">
          <div className="flex items-start justify-between">
            <div>
              <p className="text-[10px] font-medium uppercase tracking-[0.12em] text-muted">
                {categoryLabels[product.category]}
              </p>
              <h3 className="mt-1 font-display text-2xl text-ink">{product.name}</h3>
            </div>
            <button onClick={onClose} aria-label="Close quick view" className="flex h-9 w-9 items-center justify-center text-ink">
              <X size={20} strokeWidth={1.6} />
            </button>
          </div>
          <Price product={product} className="mt-2 text-sm" />
          <p className="mt-3 line-clamp-3 text-sm text-muted">{product.description}</p>
          <p className="mt-4 text-[10px] font-medium uppercase tracking-[0.12em] text-muted">Size</p>
          <div className="mt-2 flex flex-wrap gap-2">
            {product.sizes.map((s) => (
              <button
                key={s}
                onClick={() => setSize(s)}
                className={`h-9 min-w-9 rounded-[2px] border px-2 text-[13px] font-medium transition-colors ${
                  size === s ? 'border-ink bg-ink text-ivory' : 'border-hairline text-ink hover:border-ink'
                }`}
              >
                {s}
              </button>
            ))}
          </div>
          <div className="mt-auto flex flex-col gap-2 pt-5">
            <button
              onClick={() => {
                addToBag(product.id, size)
                onClose()
              }}
              className="flex h-12 items-center justify-center rounded-[2px] bg-espresso text-[13px] font-medium uppercase tracking-[0.1em] text-ivory transition-colors hover:bg-ink"
            >
              Add to bag
            </button>
            <button
              onClick={() => navigate(`/product/${product.id}`)}
              className="text-[13px] font-medium uppercase tracking-[0.1em] text-ink underline underline-offset-4 hover:text-espresso"
            >
              View full details
            </button>
          </div>
        </div>
      </motion.div>
    </motion.div>
  )
}

/** 5.6 ProductCard — the core commerce unit. */
export default function ProductCard({ product, className = '' }: { product: Product; className?: string }) {
  const [loaded, setLoaded] = useState(false)
  const [quickView, setQuickView] = useState(false)

  return (
    <motion.div whileTap={{ scale: 0.97 }} transition={{ duration: 0.15 }} className={className}>
      <div className="group relative rounded-[2px] border border-hairline bg-surface transition-all duration-300 lg:hover:-translate-y-1 lg:hover:shadow-lift">
        <Link to={`/product/${product.id}`} className="block" aria-label={product.name}>
          <div className="relative aspect-[3/4] overflow-hidden rounded-t-[2px]">
            {!loaded && <div className="shimmer-block absolute inset-0 animate-shimmer" aria-hidden />}
            <img
              src={product.image}
              alt={product.name}
              loading="lazy"
              onLoad={() => setLoaded(true)}
              className={`h-full w-full object-cover transition-all duration-700 ease-ease-out-soft lg:group-hover:scale-[1.04] ${
                loaded ? 'opacity-100' : 'opacity-0'
              }`}
            />
            <div className="absolute left-2.5 top-2.5">{product.badge && <BadgePill badge={product.badge} />}</div>
            {/* Desktop quick view pill */}
            <div className="pointer-events-none absolute inset-x-0 bottom-3 hidden justify-center opacity-0 transition-all duration-250 translate-y-2 lg:group-hover:flex lg:group-hover:translate-y-0 lg:group-hover:opacity-100">
              <span className="pointer-events-auto">
                <button
                  onClick={(e) => {
                    e.preventDefault()
                    e.stopPropagation()
                    setQuickView(true)
                  }}
                  className="rounded-full bg-white/90 px-4 py-2 text-[11px] font-medium uppercase tracking-[0.1em] text-ink backdrop-blur-sm transition-colors hover:bg-white"
                >
                  Quick view
                </button>
              </span>
            </div>
          </div>
          <div className="p-3">
            <p className="text-[10px] font-medium uppercase tracking-[0.12em] text-muted">
              {categoryLabels[product.category]}
            </p>
            <h3 className="mt-1 truncate text-[15px] font-medium text-ink">{product.name}</h3>
            <div className="mt-1">
              <Price product={product} />
            </div>
          </div>
        </Link>
        <WishlistHeart productId={product.id} className="absolute right-2.5 top-2.5" />
      </div>

      <AnimatePresence>{quickView && <QuickView product={product} onClose={() => setQuickView(false)} />}</AnimatePresence>
    </motion.div>
  )
}
