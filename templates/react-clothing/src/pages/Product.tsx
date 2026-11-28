import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { AnimatePresence, motion } from 'framer-motion'
import {
  Check,
  ChevronRight,
  Heart,
  Instagram,
  MessageCircle,
  Minus,
  Plus,
  Ruler,
  ShieldCheck,
  ShoppingBag,
  Sparkles,
  Truck,
  X,
} from 'lucide-react'
import ProductCard from '@/components/ProductCard'
import { FadeUp } from '@/components/Reveal'
import {
  INSTAGRAM_URL,
  WHATSAPP_URL,
  getProduct,
  products,
} from '@/data/products'
import { useStore } from '@/hooks/useStore'

export default function ProductPage() {
  const { id } = useParams()
  // Default to first product if id is invalid or missing
  const product = getProduct(id) || products[0]

  const { addToBag, isWishlisted, toggleWishlist } = useStore()
  const wishlisted = isWishlisted(product.id)

  const galleryImages = product.gallery && product.gallery.length > 0 ? product.gallery : [product.image]
  const [selectedImage, setSelectedImage] = useState(galleryImages[0])
  const [selectedColor, setSelectedColor] = useState(product.colors[0] || 'Default')
  const [selectedSize, setSelectedSize] = useState(product.sizes[0] || 'M')
  const [quantity, setQuantity] = useState(1)
  const [sizeGuideOpen, setSizeGuideOpen] = useState(false)
  const [activeTab, setActiveTab] = useState<'details' | 'care' | 'shipping'>('details')
  const [addedToast, setAddedToast] = useState(false)

  const handleAdd = () => {
    addToBag(product.id, selectedSize, quantity)
    setAddedToast(true)
    setTimeout(() => setAddedToast(false), 3000)
  }

  const igMessage = encodeURIComponent(
    `Hi Aster & Thread! I'd like to order the "${product.name}" in ${selectedColor}, size ${selectedSize} (Qty: ${quantity}). Price: $${product.price * quantity}.`
  )
  const whatsappUrl = `${WHATSAPP_URL}?text=${igMessage}`

  const relatedProducts = products
    .filter((p) => p.id !== product.id && p.category === product.category)
    .slice(0, 4)

  return (
    <div className="pb-24 pt-6">
      {/* Breadcrumbs */}
      <div className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <nav className="flex items-center space-x-2 text-xs text-muted">
          <Link to="/" className="hover:text-ink">
            Home
          </Link>
          <ChevronRight size={12} />
          <Link to="/shop" className="hover:text-ink">
            Shop
          </Link>
          <ChevronRight size={12} />
          <Link to={`/shop?category=${product.category}`} className="capitalize hover:text-ink">
            {product.category}
          </Link>
          <ChevronRight size={12} />
          <span className="font-medium text-ink truncate max-w-[200px]">{product.name}</span>
        </nav>
      </div>

      {/* Main Product Layout */}
      <div className="mx-auto mt-6 max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="grid grid-cols-1 gap-y-10 lg:grid-cols-12 lg:gap-x-12">
          {/* Left: Gallery */}
          <div className="lg:col-span-7">
            <div className="flex flex-col-reverse gap-4 md:flex-row">
              {/* Thumbnails */}
              {galleryImages.length > 1 && (
                <div className="flex gap-3 overflow-x-auto md:flex-col md:overflow-y-auto max-h-[500px] scrollbar-none">
                  {galleryImages.map((img, idx) => (
                    <button
                      key={idx}
                      onClick={() => setSelectedImage(img)}
                      className={`relative aspect-[3/4] w-20 shrink-0 overflow-hidden rounded-[2px] border transition-all ${
                        selectedImage === img
                          ? 'border-espresso ring-1 ring-espresso'
                          : 'border-hairline opacity-75 hover:opacity-100'
                      }`}
                    >
                      <img src={img} alt={`${product.name} view ${idx + 1}`} className="h-full w-full object-cover" />
                    </button>
                  ))}
                </div>
              )}

              {/* Main Image */}
              <div className="relative aspect-[3/4] flex-1 overflow-hidden rounded-[2px] border border-hairline bg-surface">
                <motion.img
                  key={selectedImage}
                  initial={{ opacity: 0.85 }}
                  animate={{ opacity: 1 }}
                  transition={{ duration: 0.3 }}
                  src={selectedImage}
                  alt={product.name}
                  className="h-full w-full object-cover"
                />
                {product.badge && (
                  <span className="absolute left-4 top-4 rounded-full bg-ivory/95 px-3 py-1 text-xs font-medium uppercase tracking-[0.08em] text-camel shadow-sm">
                    {product.badge}
                  </span>
                )}
                {/* Wishlist button */}
                <button
                  onClick={() => toggleWishlist(product.id)}
                  aria-label="Wishlist"
                  className="absolute right-4 top-4 flex h-10 w-10 items-center justify-center rounded-full bg-surface/90 text-ink shadow-md transition-colors hover:bg-surface"
                >
                  <Heart
                    size={20}
                    className={wishlisted ? 'fill-espresso stroke-espresso' : 'stroke-ink'}
                  />
                </button>
              </div>
            </div>
          </div>

          {/* Right: Product Details & Purchase Form */}
          <div className="flex flex-col lg:col-span-5">
            <div>
              <span className="text-xs font-medium uppercase tracking-[0.14em] text-camel">
                {product.category} Collection
              </span>
              <h1 className="mt-1 font-display text-3xl font-medium tracking-tight text-ink sm:text-4xl">
                {product.name}
              </h1>

              {/* Price */}
              <div className="mt-3 flex items-baseline gap-3">
                <span className="font-display text-2xl font-medium text-ink">${product.price}</span>
                {product.compareAtPrice && (
                  <span className="text-base text-muted line-through">${product.compareAtPrice}</span>
                )}
                {product.compareAtPrice && (
                  <span className="rounded-full bg-sale/10 px-2.5 py-0.5 text-xs font-medium text-sale">
                    Save ${product.compareAtPrice - product.price}
                  </span>
                )}
              </div>

              <p className="mt-4 text-sm leading-relaxed text-muted">{product.description}</p>
            </div>

            <div className="my-6 border-t border-hairline" />

            {/* Color Selection */}
            {product.colors && product.colors.length > 0 && (
              <div className="mb-6">
                <div className="flex items-center justify-between">
                  <label className="text-xs font-medium uppercase tracking-[0.1em] text-muted">
                    Color: <span className="text-ink font-semibold">{selectedColor}</span>
                  </label>
                </div>
                <div className="mt-2.5 flex flex-wrap gap-2.5">
                  {product.colors.map((c) => (
                    <button
                      key={c}
                      onClick={() => setSelectedColor(c)}
                      className={`rounded-[2px] border px-3.5 py-1.5 text-xs font-medium transition-all ${
                        selectedColor === c
                          ? 'border-espresso bg-espresso text-ivory'
                          : 'border-hairline bg-surface text-ink hover:border-ink'
                      }`}
                    >
                      {c}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* Size Selection */}
            {product.sizes && product.sizes.length > 0 && (
              <div className="mb-6">
                <div className="flex items-center justify-between">
                  <label className="text-xs font-medium uppercase tracking-[0.1em] text-muted">
                    Size: <span className="text-ink font-semibold">{selectedSize}</span>
                  </label>
                  <button
                    onClick={() => setSizeGuideOpen(true)}
                    className="inline-flex items-center gap-1 text-xs font-medium text-espresso underline hover:text-ink"
                  >
                    <Ruler size={13} /> Size Guide
                  </button>
                </div>
                <div className="mt-2.5 flex flex-wrap gap-2">
                  {product.sizes.map((s) => (
                    <button
                      key={s}
                      onClick={() => setSelectedSize(s)}
                      className={`flex h-10 min-w-10 items-center justify-center rounded-[2px] border px-3 text-xs font-medium transition-all ${
                        selectedSize === s
                          ? 'border-ink bg-ink text-ivory shadow-sm'
                          : 'border-hairline bg-surface text-ink hover:border-ink'
                      }`}
                    >
                      {s}
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* Quantity Selector */}
            <div className="mb-6">
              <label className="text-xs font-medium uppercase tracking-[0.1em] text-muted">
                Quantity
              </label>
              <div className="mt-2 flex h-10 w-32 items-center rounded-[2px] border border-hairline bg-surface">
                <button
                  onClick={() => setQuantity(Math.max(1, quantity - 1))}
                  className="flex h-full w-10 items-center justify-center text-muted hover:text-ink"
                  aria-label="Decrease quantity"
                >
                  <Minus size={14} />
                </button>
                <span className="flex-1 text-center text-xs font-semibold text-ink">{quantity}</span>
                <button
                  onClick={() => setQuantity(quantity + 1)}
                  className="flex h-full w-10 items-center justify-center text-muted hover:text-ink"
                  aria-label="Increase quantity"
                >
                  <Plus size={14} />
                </button>
              </div>
            </div>

            {/* Main Action Buttons */}
            <div className="space-y-3">
              <button
                onClick={handleAdd}
                className="flex w-full items-center justify-center gap-2 rounded-[2px] bg-espresso py-3.5 text-xs font-medium uppercase tracking-[0.12em] text-ivory transition-all hover:bg-ink active:scale-[0.99]"
              >
                <ShoppingBag size={16} />
                <span>Add to Bag — ${product.price * quantity}</span>
              </button>

              {/* Instant Social Ordering CTAs */}
              <div className="grid grid-cols-2 gap-3 pt-2">
                <a
                  href={INSTAGRAM_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="flex items-center justify-center gap-1.5 rounded-[2px] border border-hairline bg-surface py-2.5 text-xs font-medium text-ink transition-colors hover:border-ink"
                >
                  <Instagram size={15} className="text-pink-600" />
                  <span>Order on IG DM</span>
                </a>
                <a
                  href={whatsappUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="flex items-center justify-center gap-1.5 rounded-[2px] border border-hairline bg-surface py-2.5 text-xs font-medium text-ink transition-colors hover:border-emerald-600"
                >
                  <MessageCircle size={15} className="text-emerald-600" />
                  <span>WhatsApp Chat</span>
                </a>
              </div>
            </div>

            {/* Added to Bag Toast Notification */}
            <AnimatePresence>
              {addedToast && (
                <motion.div
                  initial={{ opacity: 0, y: 10 }}
                  animate={{ opacity: 1, y: 0 }}
                  exit={{ opacity: 0 }}
                  className="mt-3 flex items-center justify-between rounded-[2px] bg-emerald-900/90 px-4 py-2.5 text-xs font-medium text-ivory backdrop-blur-sm"
                >
                  <span className="flex items-center gap-2">
                    <Check size={14} className="text-emerald-400" /> Added {product.name} ({selectedSize}) to bag!
                  </span>
                </motion.div>
              )}
            </AnimatePresence>

            {/* Guarantees / Badges */}
            <div className="mt-8 grid grid-cols-3 gap-2 rounded-[2px] border border-hairline bg-surface/50 p-3 text-center">
              <div className="flex flex-col items-center gap-1">
                <Truck size={16} className="text-espresso" />
                <span className="text-[11px] font-medium text-ink">Free Express Shipping</span>
              </div>
              <div className="flex flex-col items-center gap-1 border-x border-hairline">
                <ShieldCheck size={16} className="text-espresso" />
                <span className="text-[11px] font-medium text-ink">Direct IG Concierge</span>
              </div>
              <div className="flex flex-col items-center gap-1">
                <Sparkles size={16} className="text-espresso" />
                <span className="text-[11px] font-medium text-ink">Organic & Ethical</span>
              </div>
            </div>

            {/* Information Accordion Tabs */}
            <div className="mt-8 border-t border-hairline pt-6">
              <div className="flex border-b border-hairline text-xs font-medium uppercase tracking-[0.1em]">
                <button
                  onClick={() => setActiveTab('details')}
                  className={`pb-3 pr-4 transition-colors ${
                    activeTab === 'details'
                      ? 'border-b-2 border-espresso text-espresso'
                      : 'text-muted hover:text-ink'
                  }`}
                >
                  Details & Fit
                </button>
                <button
                  onClick={() => setActiveTab('care')}
                  className={`px-4 pb-3 transition-colors ${
                    activeTab === 'care'
                      ? 'border-b-2 border-espresso text-espresso'
                      : 'text-muted hover:text-ink'
                  }`}
                >
                  Fabric & Care
                </button>
                <button
                  onClick={() => setActiveTab('shipping')}
                  className={`px-4 pb-3 transition-colors ${
                    activeTab === 'shipping'
                      ? 'border-b-2 border-espresso text-espresso'
                      : 'text-muted hover:text-ink'
                  }`}
                >
                  IG Ordering & Delivery
                </button>
              </div>

              <div className="pt-4 text-xs leading-relaxed text-muted">
                {activeTab === 'details' && (
                  <div className="space-y-2">
                    <p>• Relaxed silhouette crafted for effortless layering across seasons.</p>
                    <p>• Horn buttons and double-stitched reinforced stress points.</p>
                    <p>• Designed in our Bangalore studio, hand-tailored in small, mindful batches.</p>
                  </div>
                )}
                {activeTab === 'care' && (
                  <div className="space-y-2">
                    <p>• 100% natural, breathable fibers without synthetic blends.</p>
                    <p>• Dry clean recommended for heavy wool outer pieces.</p>
                    <p>• Machine wash cold delicate cycle with mild detergent for shirts & tees.</p>
                  </div>
                )}
                {activeTab === 'shipping' && (
                  <div className="space-y-2">
                    <p>• Fast order confirmation via Instagram DM or WhatsApp.</p>
                    <p>• Ships via express courier within 24-48 hours of order confirmation.</p>
                    <p>• Easy exchanges within 7 days of delivery.</p>
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* Related Products Section */}
      {relatedProducts.length > 0 && (
        <section className="mx-auto mt-20 max-w-7xl px-4 sm:px-6 lg:px-8">
          <FadeUp>
            <div className="flex items-end justify-between border-b border-hairline pb-4">
              <div>
                <span className="text-xs font-medium uppercase tracking-[0.14em] text-camel">
                  Curated Pairings
                </span>
                <h2 className="mt-1 font-display text-2xl font-medium text-ink sm:text-3xl">
                  You May Also Like
                </h2>
              </div>
              <Link to="/shop" className="text-xs font-medium uppercase tracking-[0.1em] text-espresso hover:underline">
                View All →
              </Link>
            </div>
            <div className="mt-8 grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4">
              {relatedProducts.map((p) => (
                <ProductCard key={p.id} product={p} />
              ))}
            </div>
          </FadeUp>
        </section>
      )}

      {/* Size Guide Modal */}
      <AnimatePresence>
        {sizeGuideOpen && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            className="fixed inset-0 z-50 flex items-center justify-center bg-night/50 backdrop-blur-sm p-4"
            onClick={() => setSizeGuideOpen(false)}
          >
            <motion.div
              initial={{ scale: 0.95, opacity: 0 }}
              animate={{ scale: 1, opacity: 1 }}
              exit={{ scale: 0.95, opacity: 0 }}
              onClick={(e) => e.stopPropagation()}
              className="w-full max-w-lg rounded-[2px] bg-surface p-6 shadow-2xl"
            >
              <div className="flex items-center justify-between border-b border-hairline pb-4">
                <div className="flex items-center gap-2">
                  <Ruler size={18} className="text-espresso" />
                  <h3 className="font-display text-xl font-medium text-ink">Size & Measurement Guide</h3>
                </div>
                <button onClick={() => setSizeGuideOpen(false)} className="text-muted hover:text-ink">
                  <X size={20} />
                </button>
              </div>

              <div className="mt-4">
                <p className="text-xs text-muted">
                  All measurements are in inches. Our garments feature an intentional, relaxed editorial fit.
                </p>
                <div className="mt-4 overflow-x-auto">
                  <table className="w-full text-left text-xs">
                    <thead>
                      <tr className="border-b border-hairline bg-ivory text-ink">
                        <th className="p-2.5 font-medium">Size</th>
                        <th className="p-2.5 font-medium">Chest / Bust</th>
                        <th className="p-2.5 font-medium">Waist</th>
                        <th className="p-2.5 font-medium">Hip</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-hairline text-muted">
                      <tr>
                        <td className="p-2.5 font-semibold text-ink">XS</td>
                        <td className="p-2.5">32 - 34"</td>
                        <td className="p-2.5">25 - 27"</td>
                        <td className="p-2.5">35 - 37"</td>
                      </tr>
                      <tr>
                        <td className="p-2.5 font-semibold text-ink">S</td>
                        <td className="p-2.5">35 - 37"</td>
                        <td className="p-2.5">28 - 30"</td>
                        <td className="p-2.5">38 - 40"</td>
                      </tr>
                      <tr>
                        <td className="p-2.5 font-semibold text-ink">M</td>
                        <td className="p-2.5">38 - 40"</td>
                        <td className="p-2.5">31 - 33"</td>
                        <td className="p-2.5">41 - 43"</td>
                      </tr>
                      <tr>
                        <td className="p-2.5 font-semibold text-ink">L</td>
                        <td className="p-2.5">41 - 43"</td>
                        <td className="p-2.5">34 - 36"</td>
                        <td className="p-2.5">44 - 46"</td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>

              <div className="mt-6 flex justify-end">
                <button
                  onClick={() => setSizeGuideOpen(false)}
                  className="rounded-[2px] bg-espresso px-5 py-2 text-xs font-medium uppercase tracking-[0.1em] text-ivory hover:bg-ink"
                >
                  Got It
                </button>
              </div>
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
