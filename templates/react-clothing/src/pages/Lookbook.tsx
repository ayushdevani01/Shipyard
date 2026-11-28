import { Link } from 'react-router'
import { motion } from 'framer-motion'
import { ArrowRight, Instagram, Sparkles } from 'lucide-react'
import ProductCard from '@/components/ProductCard'
import { FadeUp } from '@/components/Reveal'
import { products } from '@/data/products'

export default function Lookbook() {
  const coatProduct = products.find((p) => p.id === 'camden-wool-coat')
  const linenProduct = products.find((p) => p.id === 'sand-linen-shirt')
  const pinaforeProduct = products.find((p) => p.id === 'rose-cord-pinafore')

  return (
    <div className="bg-ivory pb-24">
      {/* Hero Header */}
      <section className="relative min-h-[75vh] flex items-center justify-center overflow-hidden bg-night text-ivory">
        <div className="absolute inset-0 z-0">
          <img
            src={`${import.meta.env.BASE_URL}lb-hero.jpg`}
            alt="Autumn Editorial Lookbook"
            className="h-full w-full object-cover opacity-60 filter brightness-[0.85]"
          />
          <div className="absolute inset-0 bg-gradient-to-t from-night via-night/30 to-transparent" />
        </div>

        <div className="relative z-10 mx-auto max-w-4xl px-4 py-20 text-center">
          <motion.span
            initial={{ opacity: 0, y: 15 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.6 }}
            className="text-xs font-medium uppercase tracking-[0.2em] text-camel"
          >
            Autumn / Winter Editorial 2025
          </motion.span>
          <motion.h1
            initial={{ opacity: 0, y: 25 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.7, delay: 0.15 }}
            className="mt-4 font-display text-4xl font-normal leading-tight tracking-tight sm:text-6xl lg:text-7xl"
          >
            The Art of <em className="font-serif italic font-normal">Staying In</em>
          </motion.h1>
          <motion.p
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.7, delay: 0.3 }}
            className="mx-auto mt-4 max-w-xl text-sm leading-relaxed text-ivory/80 sm:text-base"
          >
            A visual ode to tactile warmth, soft double-faced wools, and relaxed tailoring. Crafted for slow mornings and quiet afternoons.
          </motion.p>
        </div>
      </section>

      {/* Chapter 01: Quiet Mornings */}
      <section className="mx-auto max-w-7xl px-4 pt-20 sm:px-6 lg:px-8">
        <FadeUp>
          <div className="flex flex-col items-center text-center">
            <span className="text-xs font-semibold uppercase tracking-[0.16em] text-camel">
              Chapter 01
            </span>
            <h2 className="mt-2 font-display text-3xl font-medium tracking-tight text-ink sm:text-4xl">
              Quiet Mornings & Heavy Knits
            </h2>
            <p className="mt-2 max-w-md text-sm text-muted">
              Soft textures that embrace the skin. Oversized silhouettes created to wrap around you like a warm blanket.
            </p>
          </div>
        </FadeUp>

        <div className="mt-12 grid grid-cols-1 items-center gap-8 lg:grid-cols-12 lg:gap-12">
          {/* Main Visual */}
          <div className="relative aspect-[4/5] overflow-hidden rounded-[2px] border border-hairline lg:col-span-7">
            <img
              src={`${import.meta.env.BASE_URL}lb-ch1.jpg`}
              alt="Chapter 01 Look"
              className="h-full w-full object-cover transition-transform duration-1000 hover:scale-[1.02]"
            />
          </div>

          {/* Editorial Quote & Featured Piece */}
          <div className="flex flex-col justify-center space-y-8 lg:col-span-5">
            <blockquote className="border-l-2 border-camel pl-6">
              <p className="font-display text-xl italic leading-relaxed text-ink sm:text-2xl">
                "We don't design for occasions. We design for the quiet gaps between them — the tea breaks, the Sunday walks, the late train home."
              </p>
              <cite className="mt-3 block text-xs font-medium uppercase tracking-[0.1em] text-muted not-italic">
                — Aster & Thread Atelier
              </cite>
            </blockquote>

            {coatProduct && (
              <div className="rounded-[2px] border border-hairline bg-surface p-4 shadow-sm">
                <span className="text-[10px] font-semibold uppercase tracking-[0.12em] text-camel">
                  Featured Piece
                </span>
                <div className="mt-2 flex items-center gap-4">
                  <img
                    src={coatProduct.image}
                    alt={coatProduct.name}
                    className="h-20 w-16 rounded-[2px] object-cover"
                  />
                  <div>
                    <h3 className="font-display text-lg font-medium text-ink">{coatProduct.name}</h3>
                    <p className="text-xs text-muted">${coatProduct.price}</p>
                    <Link
                      to={`/product/${coatProduct.id}`}
                      className="mt-2 inline-flex items-center gap-1 text-xs font-medium uppercase tracking-[0.08em] text-espresso hover:underline"
                    >
                      View Piece <ArrowRight size={12} />
                    </Link>
                  </div>
                </div>
              </div>
            )}
          </div>
        </div>
      </section>

      {/* Full Bleed Editorial Banner */}
      <section className="relative my-24 overflow-hidden py-24 bg-night text-ivory">
        <div className="absolute inset-0 z-0">
          <img
            src={`${import.meta.env.BASE_URL}lookbook-band.jpg`}
            alt="Lookbook Atmosphere"
            className="h-full w-full object-cover opacity-45 filter brightness-90"
          />
        </div>
        <div className="relative z-10 mx-auto max-w-3xl px-4 text-center">
          <Sparkles size={24} className="mx-auto text-camel" />
          <h2 className="mt-4 font-display text-3xl font-normal leading-snug sm:text-4xl lg:text-5xl">
            "Fibers born of the earth, woven to last a lifetime."
          </h2>
          <p className="mt-4 text-xs font-medium uppercase tracking-[0.16em] text-ivory/70">
            European Linen • Organic Wool • Soft Brushed Cottons
          </p>
        </div>
      </section>

      {/* Chapter 02: Structured Calm */}
      <section className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <FadeUp>
          <div className="flex flex-col items-center text-center">
            <span className="text-xs font-semibold uppercase tracking-[0.16em] text-camel">
              Chapter 02
            </span>
            <h2 className="mt-2 font-display text-3xl font-medium tracking-tight text-ink sm:text-4xl">
              Structured Calm & Tailored Linen
            </h2>
            <p className="mt-2 max-w-md text-sm text-muted">
              Clean cuts that drape effortlessly. Designed for movement and unstructured sophistication.
            </p>
          </div>
        </FadeUp>

        <div className="mt-12 grid grid-cols-1 gap-8 md:grid-cols-2 lg:grid-cols-12 lg:gap-12">
          {/* Visual 1 */}
          <div className="relative aspect-[3/4] overflow-hidden rounded-[2px] border border-hairline lg:col-span-6">
            <img
              src={`${import.meta.env.BASE_URL}lb-ch2.jpg`}
              alt="Tailored Linen Look"
              className="h-full w-full object-cover"
            />
          </div>

          {/* Visual 2 & Product */}
          <div className="flex flex-col justify-between space-y-6 lg:col-span-6">
            <div className="relative aspect-[4/3] overflow-hidden rounded-[2px] border border-hairline">
              <img
                src={`${import.meta.env.BASE_URL}lb-detail.jpg`}
                alt="Detail Stitching"
                className="h-full w-full object-cover"
              />
            </div>
            {linenProduct && (
              <div className="rounded-[2px] border border-hairline bg-surface p-5 shadow-sm">
                <span className="text-[10px] font-semibold uppercase tracking-[0.12em] text-camel">
                  The Essential Camp Shirt
                </span>
                <h3 className="mt-1 font-display text-xl font-medium text-ink">{linenProduct.name}</h3>
                <p className="mt-1 text-xs text-muted leading-relaxed">{linenProduct.description}</p>
                <div className="mt-4 flex items-center justify-between">
                  <span className="font-display text-lg font-medium text-ink">${linenProduct.price}</span>
                  <Link
                    to={`/product/${linenProduct.id}`}
                    className="rounded-[2px] bg-espresso px-4 py-2 text-xs font-medium uppercase tracking-[0.1em] text-ivory transition-colors hover:bg-ink"
                  >
                    Shop Look
                  </Link>
                </div>
              </div>
            )}
          </div>
        </div>
      </section>

      {/* Chapter 03: Little Atelier (Kids) */}
      <section className="mx-auto max-w-7xl px-4 pt-24 sm:px-6 lg:px-8">
        <FadeUp>
          <div className="flex flex-col items-center text-center">
            <span className="text-xs font-semibold uppercase tracking-[0.16em] text-camel">
              Chapter 03
            </span>
            <h2 className="mt-2 font-display text-3xl font-medium tracking-tight text-ink sm:text-4xl">
              Little Atelier (Boys & Girls)
            </h2>
            <p className="mt-2 max-w-md text-sm text-muted">
              Durable, soft-washed corduroys and denims built for playground adventures and Sunday family dinners.
            </p>
          </div>
        </FadeUp>

        <div className="mt-12 grid grid-cols-1 items-center gap-8 lg:grid-cols-12 lg:gap-12">
          <div className="relative aspect-[4/5] overflow-hidden rounded-[2px] border border-hairline lg:col-span-7">
            <img
              src={`${import.meta.env.BASE_URL}lb-ch3.jpg`}
              alt="Kids Editorial Look"
              className="h-full w-full object-cover"
            />
          </div>

          <div className="space-y-6 lg:col-span-5">
            {pinaforeProduct && (
              <ProductCard product={pinaforeProduct} />
            )}
          </div>
        </div>
      </section>

      {/* Footer CTA */}
      <section className="mx-auto mt-24 max-w-4xl px-4 text-center">
        <div className="rounded-[2px] border border-hairline bg-surface p-10 shadow-sm">
          <span className="text-xs font-semibold uppercase tracking-[0.14em] text-camel">
            Ready to explore?
          </span>
          <h2 className="mt-2 font-display text-3xl font-medium text-ink sm:text-4xl">
            Browse the Entire Collection
          </h2>
          <p className="mt-2 text-sm text-muted">
            All garments available in limited batches with personalized order assistance via Instagram DM.
          </p>
          <div className="mt-6 flex flex-wrap justify-center gap-4">
            <Link
              to="/shop"
              className="rounded-[2px] bg-espresso px-6 py-3 text-xs font-medium uppercase tracking-[0.12em] text-ivory transition-colors hover:bg-ink"
            >
              Shop Full Collection
            </Link>
            <a
              href="https://instagram.com/aster.and.thread"
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-2 rounded-[2px] border border-hairline px-6 py-3 text-xs font-medium uppercase tracking-[0.12em] text-ink hover:border-ink"
            >
              <Instagram size={15} /> Follow @aster.and.thread
            </a>
          </div>
        </div>
      </section>
    </div>
  )
}
