import { useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { Link } from 'react-router'
import { AnimatePresence, motion, useReducedMotion, useScroll, useTransform } from 'framer-motion'
import type { MotionValue } from 'framer-motion'
import { ArrowLeft, ArrowRight, Check, Heart, Instagram, Star } from 'lucide-react'
import ProductCard from '@/components/ProductCard'
import { EASE_OUT, FadeUp, SectionHeader, SplitWords } from '@/components/Reveal'
import { btnPrimary, btnPrimaryLight, btnTextLink } from '@/components/buttons'
import {
  INSTAGRAM_HANDLE,
  INSTAGRAM_URL,
  bestsellers,
  categoryCounts,
  categoryLabels,
  newArrivals,
  type Category,
} from '@/data/products'

/* ------------------------------------------------------------------ */
/* Section 1 — Hero                                                    */
/* ------------------------------------------------------------------ */

function HeroTitle({ light }: { light: boolean }) {
  const words = ['Clothes', 'that', 'feel', 'like']
  return (
    <motion.h1
      initial="hidden"
      animate="show"
      variants={{ hidden: {}, show: { transition: { staggerChildren: 0.07, delayChildren: 0.45 } } }}
      className={`font-display text-[34px] font-medium leading-[1.15] lg:text-[64px] lg:leading-[1.08] ${
        light ? 'text-night-text' : 'text-ink'
      }`}
    >
      {words.map((w) => (
        <span key={w} className="inline-block overflow-hidden pb-[0.1em] -mb-[0.1em] align-bottom">
          <motion.span
            className="inline-block will-change-transform"
            variants={{ hidden: { y: '110%' }, show: { y: 0, transition: { duration: 0.7, ease: EASE_OUT } } }}
          >
            {w}
          </motion.span>
          <span>&nbsp;</span>
        </span>
      ))}
      <span className="inline-block overflow-hidden pb-[0.12em] -mb-[0.12em] align-bottom">
        <motion.em
          className="inline-block will-change-transform"
          variants={{ hidden: { y: '110%' }, show: { y: 0, transition: { duration: 0.7, ease: EASE_OUT } } }}
        >
          home.
        </motion.em>
      </span>
    </motion.h1>
  )
}

function HeroText({ light }: { light: boolean }) {
  return (
    <div className="flex flex-col items-start gap-4">
      <motion.span
        initial={{ opacity: 0, y: 16 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.5, delay: 0.3, ease: EASE_OUT }}
        className={`text-[12px] font-medium uppercase tracking-[0.12em] ${light ? 'text-ivory' : 'text-muted'}`}
      >
        Autumn Edit — 2025
      </motion.span>
      <HeroTitle light={light} />
      <motion.p
        initial={{ opacity: 0, y: 20 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.5, delay: 0.9, ease: EASE_OUT }}
        className={`max-w-[30ch] text-[15px] leading-[1.65] ${light ? 'text-ivory/85' : 'text-muted'}`}
      >
        Quiet essentials for men, women, and kids — chosen by hand, sold with care.
      </motion.p>
      <motion.div
        initial={{ opacity: 0, y: 20 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.5, delay: 1.05, ease: EASE_OUT }}
        className="mt-2 flex flex-wrap items-center gap-5"
      >
        <Link to="/shop" className={light ? btnPrimaryLight : btnPrimary}>
          Shop New Arrivals
        </Link>
        {!light && (
          <Link to="/lookbook" className={btnTextLink}>
            Explore the Lookbook
            <ArrowRight size={15} className="transition-transform duration-250 group-hover:translate-x-1" />
          </Link>
        )}
      </motion.div>
    </div>
  )
}

function Hero() {
  const ref = useRef<HTMLElement>(null)
  const reduce = useReducedMotion()
  const { scrollYProgress } = useScroll({ target: ref, offset: ['start start', 'end start'] })
  const parallaxY: MotionValue<string> = useTransform(scrollYProgress, [0, 1], ['0%', '8%'])

  const imgMotion = reduce
    ? {}
    : { initial: { scale: 1.08 }, animate: { scale: 1 }, transition: { duration: 1.2, ease: EASE_OUT } }

  return (
    <section ref={ref} className="relative overflow-hidden bg-night lg:bg-ivory" aria-label="Autumn Edit hero">
      {/* Mobile: full-bleed image + scrim, content in lower third */}
      <div className="relative h-[78dvh] lg:hidden">
        <motion.div className="absolute inset-0" style={reduce ? undefined : { y: parallaxY }}>
          <motion.img
            src={`${import.meta.env.BASE_URL}hero-main.jpg`}
            alt="Woman in a camel wool coat in warm morning light"
            loading="eager"
            fetchPriority="high"
            className="absolute inset-0 h-[112%] w-full object-cover object-top"
            {...imgMotion}
          />
        </motion.div>
        <motion.div
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={{ duration: 0.8 }}
          className="absolute inset-0"
          style={{ background: 'linear-gradient(180deg, transparent 30%, rgba(23,19,14,0.55) 100%)' }}
        />
        <div className="absolute inset-x-0 bottom-0 px-5 pb-12">
          <HeroText light />
        </div>
      </div>

      {/* Desktop: asymmetric 40/60 editorial split */}
      <div className="hidden lg:grid lg:h-[88vh] lg:grid-cols-[40%_60%]">
        <div className="flex flex-col justify-center bg-ivory pl-16 pr-10">
          <HeroText light={false} />
        </div>
        <div className="relative overflow-hidden">
          <motion.div className="absolute inset-0" style={reduce ? undefined : { y: parallaxY }}>
            <motion.img
              src={`${import.meta.env.BASE_URL}hero-main.jpg`}
              alt="Woman in a camel wool coat in warm morning light"
              loading="eager"
              fetchPriority="high"
              className="absolute inset-0 h-[112%] w-full object-cover object-top"
              {...imgMotion}
            />
          </motion.div>
        </div>
      </div>

      {/* Scroll cue — desktop only */}
      <div className="pointer-events-none absolute bottom-6 left-1/2 hidden -translate-x-1/2 flex-col items-center lg:flex">
        <div className="relative h-12 w-px bg-camel/50">
          <span className="absolute left-1/2 top-0 h-1.5 w-1.5 -translate-x-1/2 rounded-full bg-camel animate-scroll-dot" />
        </div>
      </div>
    </section>
  )
}

/* ------------------------------------------------------------------ */
/* Section 2 — Category tiles                                          */
/* ------------------------------------------------------------------ */

const CAT_IMAGES: Record<Category, string> = {
  men: `${import.meta.env.BASE_URL}cat-men.jpg`,
  women: `${import.meta.env.BASE_URL}cat-women.jpg`,
  boys: `${import.meta.env.BASE_URL}cat-boys.jpg`,
  girls: `${import.meta.env.BASE_URL}cat-girls.jpg`,
}

function CategoryTiles() {
  return (
    <section className="bg-ivory px-5 py-12 lg:px-12 lg:py-24" aria-label="Shop by category">
      <div className="mx-auto max-w-[1280px]">
        <SectionHeader
          eyebrow="Shop by category"
          title="For the whole family"
          link={
            <Link to="/shop" className={btnTextLink}>
              View all
              <ArrowRight size={15} className="transition-transform duration-250 group-hover:translate-x-1" />
            </Link>
          }
        />
        <div className="mt-8 grid grid-cols-2 gap-3 lg:mt-12 lg:grid-cols-4 lg:gap-6">
          {(Object.keys(CAT_IMAGES) as Category[]).map((cat, i) => (
            <FadeUp key={cat} delay={i * 0.09} y={32} duration={0.65} amount={0.15}>
              <motion.div whileTap={{ scale: 0.97 }} transition={{ duration: 0.15 }}>
                <Link
                  to={`/shop?cat=${cat}`}
                  className="group relative block aspect-[3/4] overflow-hidden rounded-[2px]"
                  aria-label={`Shop ${categoryLabels[cat]}`}
                >
                  <motion.img
                    src={CAT_IMAGES[cat]}
                    alt={categoryLabels[cat]}
                    loading="lazy"
                    initial={{ scale: 1.06 }}
                    whileInView={{ scale: 1 }}
                    viewport={{ once: true, amount: 0.2 }}
                    transition={{ duration: 0.9, ease: EASE_OUT }}
                    className="h-full w-full object-cover transition-transform duration-700 ease-ease-out-soft lg:group-hover:scale-[1.05]"
                  />
                  <div
                    className="absolute inset-0"
                    style={{ background: 'linear-gradient(180deg, transparent 55%, rgba(23,19,14,0.35) 100%)' }}
                  />
                  <div className="pointer-events-none absolute inset-3 border border-ivory/0 transition-all duration-500 lg:group-hover:border-ivory/70" />
                  <div className="absolute bottom-0 left-0 p-4 transition-transform duration-500 lg:group-hover:-translate-y-1.5">
                    <span className="font-display text-[22px] font-medium text-ivory">{categoryLabels[cat]}</span>
                    <span className="mt-0.5 block text-[11px] font-medium uppercase tracking-[0.1em] text-ivory/80">
                      {categoryCounts[cat]} pieces
                    </span>
                  </div>
                </Link>
              </motion.div>
            </FadeUp>
          ))}
        </div>
      </div>
    </section>
  )
}

/* ------------------------------------------------------------------ */
/* Section 3 — New arrivals (swipe row)                                */
/* ------------------------------------------------------------------ */

function NewArrivals() {
  const rowRef = useRef<HTMLDivElement>(null)
  const scrollByCards = (dir: 1 | -1) => {
    const row = rowRef.current
    if (!row) return
    const card = row.querySelector<HTMLElement>('[data-card]')
    const w = card ? card.offsetWidth : row.clientWidth / 4
    row.scrollBy({ left: dir * w * 2, behavior: 'smooth' })
  }

  return (
    <section className="group/row relative bg-surface py-12 lg:py-24" aria-label="New arrivals">
      <div className="mx-auto max-w-[1280px] px-5 lg:px-12">
        <SectionHeader
          eyebrow="Just in"
          title="New arrivals"
          link={
            <Link to="/shop?sort=new" className={btnTextLink}>
              View all
              <ArrowRight size={15} className="transition-transform duration-250 group-hover:translate-x-1" />
            </Link>
          }
        />
      </div>
      <div className="relative mx-auto mt-8 max-w-[1280px] lg:mt-12">
        <div
          ref={rowRef}
          className="no-scrollbar flex snap-x snap-mandatory gap-3 overflow-x-auto px-5 lg:gap-6 lg:px-12"
        >
          {newArrivals.map((p, i) => (
            <FadeUp
              key={p.id}
              delay={i * 0.08}
              y={0}
              duration={0.6}
              amount={0.1}
              className="w-[72vw] flex-none snap-start lg:w-[calc((100%-72px)/4)]"
            >
              <div data-card>
                <ProductCard product={p} />
              </div>
            </FadeUp>
          ))}
        </div>
        {/* Edge fades + arrows (desktop) */}
        <div className="pointer-events-none absolute inset-y-0 left-0 hidden w-8 bg-gradient-to-r from-surface to-transparent lg:block" />
        <div className="pointer-events-none absolute inset-y-0 right-0 hidden w-8 bg-gradient-to-l from-surface to-transparent lg:block" />
        <button
          onClick={() => scrollByCards(-1)}
          aria-label="Scroll new arrivals left"
          className="absolute -left-1 top-1/2 hidden h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-hairline bg-surface text-ink opacity-0 shadow-lift transition-opacity duration-250 hover:text-espresso group-hover/row:opacity-100 lg:flex xl:left-2"
        >
          <ArrowLeft size={18} strokeWidth={1.6} />
        </button>
        <button
          onClick={() => scrollByCards(1)}
          aria-label="Scroll new arrivals right"
          className="absolute -right-1 top-1/2 hidden h-11 w-11 -translate-y-1/2 items-center justify-center rounded-full border border-hairline bg-surface text-ink opacity-0 shadow-lift transition-opacity duration-250 hover:text-espresso group-hover/row:opacity-100 lg:flex xl:right-2"
        >
          <ArrowRight size={18} strokeWidth={1.6} />
        </button>
      </div>
    </section>
  )
}

/* ------------------------------------------------------------------ */
/* Section 4 — Editorial lookbook band (dark)                          */
/* ------------------------------------------------------------------ */

function LookbookBand() {
  const ref = useRef<HTMLDivElement>(null)
  const reduce = useReducedMotion()
  const { scrollYProgress } = useScroll({ target: ref, offset: ['start end', 'end start'] })
  const imgY = useTransform(scrollYProgress, [0, 1], ['-6%', '6%'])

  return (
    <section className="bg-night text-night-text" aria-label="The Lookbook">
      <div className="lg:grid lg:grid-cols-[55%_45%] lg:items-center">
        <motion.div
          ref={ref}
          initial={reduce ? { opacity: 0 } : { clipPath: 'inset(12% 12% 12% 12%)', opacity: 0.6 }}
          whileInView={{ clipPath: 'inset(0% 0% 0% 0%)', opacity: 1 }}
          viewport={{ once: true, amount: 0.3 }}
          transition={{ duration: 0.9, ease: EASE_OUT }}
          className="relative aspect-[4/3] overflow-hidden lg:aspect-auto lg:h-full lg:min-h-[560px]"
        >
          <motion.img
            src={`${import.meta.env.BASE_URL}lookbook-band.jpg`}
            alt="Couple in layered autumn knits walking at golden hour"
            loading="lazy"
            className="absolute inset-0 h-[114%] w-full object-cover"
            style={reduce ? undefined : { y: imgY }}
          />
        </motion.div>
        <div className="px-5 py-12 lg:px-16 lg:py-24">
          <FadeUp y={16} duration={0.5}>
            <span className="text-[12px] font-medium uppercase tracking-[0.12em] text-camel">The Lookbook</span>
          </FadeUp>
          <blockquote className="mt-5 font-display text-[24px] font-medium italic leading-[1.3] text-night-text lg:text-[40px]">
            <SplitWords
              text="“We don't chase trends. We choose pieces you'll still love in five years.”"
              stagger={0.06}
              amount={0.7}
            />
          </blockquote>
          <FadeUp delay={0.5} y={16} duration={0.5} className="mt-5">
            <span className="text-[12px] font-medium uppercase tracking-[0.12em] text-night-muted">
              — Mara Ellison, Founder
            </span>
          </FadeUp>
          <FadeUp delay={0.65} y={16} duration={0.5} className="mt-8">
            <Link to="/lookbook" className={btnPrimaryLight}>
              Shop the Look
            </Link>
          </FadeUp>
        </div>
      </div>
    </section>
  )
}

/* ------------------------------------------------------------------ */
/* Section 5 — Bestsellers                                             */
/* ------------------------------------------------------------------ */

function Bestsellers() {
  return (
    <section className="bg-ivory px-5 py-12 lg:px-12 lg:py-24" aria-label="Bestsellers">
      <div className="mx-auto max-w-[1280px]">
        <SectionHeader
          eyebrow="Community favorites"
          title="Loved locally"
          link={
            <Link to="/shop" className={btnTextLink}>
              Shop all
              <ArrowRight size={15} className="transition-transform duration-250 group-hover:translate-x-1" />
            </Link>
          }
        />
        <div className="mt-8 grid grid-cols-2 gap-3 lg:mt-12 lg:grid-cols-4 lg:gap-6">
          {bestsellers.map((p, i) => (
            <FadeUp key={p.id} delay={i * 0.08} y={32} duration={0.6} amount={0.1}>
              <ProductCard product={p} />
            </FadeUp>
          ))}
        </div>
      </div>
    </section>
  )
}

/* ------------------------------------------------------------------ */
/* Section 6 — Instagram feed                                          */
/* ------------------------------------------------------------------ */

const IG_TILES = [
  { src: `${import.meta.env.BASE_URL}ig-1.jpg`, alt: 'Folded knits in earth tones', likes: 214 },
  { src: `${import.meta.env.BASE_URL}ig-2.jpg`, alt: 'Linen texture close-up', likes: 168 },
  { src: `${import.meta.env.BASE_URL}ig-3.jpg`, alt: 'Model in relaxed denim', likes: 342 },
  { src: `${import.meta.env.BASE_URL}ig-4.jpg`, alt: 'Kids shoes on stone steps', likes: 197 },
  { src: `${import.meta.env.BASE_URL}ig-5.jpg`, alt: 'Rail of earth-tone garments', likes: 256 },
  { src: `${import.meta.env.BASE_URL}ig-6.jpg`, alt: 'Mirror selfie in a camel coat', likes: 418 },
]

function InstagramFeed() {
  return (
    <section className="bg-surface px-5 py-12 lg:px-12 lg:py-24" aria-label="Instagram feed">
      <div className="mx-auto max-w-[1280px]">
        <SectionHeader
          align="center"
          eyebrow={INSTAGRAM_HANDLE}
          title="Straight from our feed"
        />
        <FadeUp delay={0.16} className="mt-3 text-center">
          <p className="mx-auto max-w-[38ch] text-sm text-muted">
            Most pieces are claimed in our DMs before they reach the rack. Follow along.
          </p>
        </FadeUp>
        <div className="mt-8 grid grid-cols-3 gap-1 lg:mt-12 lg:grid-cols-6 lg:gap-2">
          {IG_TILES.map((t, i) => (
            <motion.a
              key={t.src}
              href={INSTAGRAM_URL}
              target="_blank"
              rel="noreferrer"
              aria-label={`Open Instagram — ${t.alt}`}
              initial={{ opacity: 0, scale: 0.92 }}
              whileInView={{ opacity: 1, scale: 1 }}
              viewport={{ once: true, amount: 0.15 }}
              transition={{ duration: 0.5, delay: i * 0.06, ease: EASE_OUT }}
              className="group relative block aspect-square overflow-hidden"
            >
              <img
                src={t.src}
                alt={t.alt}
                loading="lazy"
                className="h-full w-full object-cover transition-transform duration-500 lg:group-hover:scale-[1.03]"
              />
              <span className="absolute inset-0 hidden flex-col items-center justify-center gap-1.5 bg-night/60 opacity-0 transition-opacity duration-250 lg:group-hover:flex lg:group-hover:opacity-100">
                <Instagram size={22} className="text-white" strokeWidth={1.6} />
                <span className="flex items-center gap-1 text-xs font-medium text-white">
                  <Heart size={12} className="fill-white" /> {t.likes}
                </span>
              </span>
            </motion.a>
          ))}
        </div>
        <FadeUp delay={0.3} className="mt-8 flex justify-center lg:mt-10">
          <a href={INSTAGRAM_URL} target="_blank" rel="noreferrer" className={`${btnPrimary} group w-full sm:w-auto`}>
            <Instagram
              size={18}
              strokeWidth={1.6}
              className="transition-transform duration-250 group-hover:-rotate-6 group-hover:scale-105"
            />
            Follow &amp; DM to Order
          </a>
        </FadeUp>
      </div>
    </section>
  )
}

/* ------------------------------------------------------------------ */
/* Section 7 — Testimonials                                            */
/* ------------------------------------------------------------------ */

const TESTIMONIALS = [
  {
    quote: 'I messaged them on Instagram at noon and wore the dress to dinner. That’s the whole review.',
    name: 'Priya S.',
    context: 'Regular since 2022',
  },
  {
    quote: 'Finally, kids’ clothes that survive the playground and still photograph well.',
    name: 'Daniel O.',
    context: 'Dad of two',
  },
  {
    quote: 'The linen shirt is the best $58 I’ve spent. Mara remembered my size from my last DM.',
    name: 'James K.',
    context: 'Local',
  },
]

function Stars({ delayBase }: { delayBase: number }) {
  return (
    <div className="flex gap-1" aria-label="5 out of 5 stars">
      {[0, 1, 2, 3, 4].map((s) => (
        <motion.span
          key={s}
          initial={{ scale: 0 }}
          whileInView={{ scale: 1 }}
          viewport={{ once: true, amount: 0.5 }}
          transition={{ duration: 0.3, delay: delayBase + s * 0.12, ease: EASE_OUT }}
          className="flex"
        >
          <Star size={14} className="fill-camel stroke-camel" />
        </motion.span>
      ))}
    </div>
  )
}

function Testimonials() {
  const rowRef = useRef<HTMLDivElement>(null)
  const [active, setActive] = useState(0)

  const onScroll = () => {
    const row = rowRef.current
    if (!row) return
    const card = row.querySelector<HTMLElement>('[data-tcard]')
    if (!card) return
    const idx = Math.round(row.scrollLeft / (card.offsetWidth + 12))
    setActive(Math.max(0, Math.min(TESTIMONIALS.length - 1, idx)))
  }

  return (
    <section className="bg-ivory px-5 py-12 lg:px-12 lg:py-24" aria-label="Testimonials">
      <div className="mx-auto max-w-[1280px]">
        <SectionHeader align="center" eyebrow="Kind words" title="From our regulars" />
        <div
          ref={rowRef}
          onScroll={onScroll}
          className="no-scrollbar mt-8 flex snap-x snap-mandatory gap-3 overflow-x-auto lg:mt-12 lg:grid lg:grid-cols-3 lg:gap-6 lg:overflow-visible"
        >
          {TESTIMONIALS.map((t, i) => (
            <FadeUp
              key={t.name}
              delay={i * 0.1}
              y={28}
              duration={0.6}
              amount={0.2}
              className="w-[84vw] flex-none snap-center lg:w-auto"
            >
              <div
                data-tcard
                className="flex h-full flex-col gap-4 rounded-[2px] border border-hairline bg-surface p-6 transition-all duration-300 lg:hover:-translate-y-1 lg:hover:shadow-lift"
              >
                <Stars delayBase={0.2 + i * 0.1} />
                <p className="font-display text-[19px] italic leading-[1.45] text-ink">“{t.quote}”</p>
                <p className="mt-auto text-[12px] font-medium uppercase tracking-[0.1em] text-muted">
                  {t.name} · {t.context}
                </p>
              </div>
            </FadeUp>
          ))}
        </div>
        <div className="mt-6 flex justify-center gap-2 lg:hidden">
          {TESTIMONIALS.map((_, i) => (
            <span
              key={i}
              className={`h-1.5 w-1.5 rounded-full transition-colors ${i === active ? 'bg-espresso' : 'bg-hairline'}`}
            />
          ))}
        </div>
      </div>
    </section>
  )
}

/* ------------------------------------------------------------------ */
/* Section 8 — Newsletter / WhatsApp signup                            */
/* ------------------------------------------------------------------ */

function Newsletter() {
  const [value, setValue] = useState('')
  const [state, setState] = useState<'idle' | 'error' | 'success'>('idle')
  const [shakeKey, setShakeKey] = useState(0)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const v = value.trim()
    const valid = /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(v) || /^[+]?[\d\s()-]{7,}$/.test(v)
    if (!valid) {
      setState('error')
      setShakeKey((k) => k + 1)
      return
    }
    setState('success')
  }

  return (
    <section className="bg-night px-5 py-16 lg:px-12 lg:py-24" aria-label="Newsletter signup">
      <div className="mx-auto flex max-w-[560px] flex-col items-center text-center">
        <FadeUp y={16} duration={0.5}>
          <span className="text-[12px] font-medium uppercase tracking-[0.12em] text-camel">Stay close</span>
        </FadeUp>
        <FadeUp delay={0.08}>
          <h2 className="mt-3 font-display text-[28px] leading-[1.15] text-night-text lg:text-4xl">
            First looks, before anyone else
          </h2>
        </FadeUp>
        <FadeUp delay={0.16}>
          <p className="mt-3 text-[15px] text-night-muted">
            One message a week — new drops, restocks, and pieces we set aside for you.
          </p>
        </FadeUp>
        <FadeUp delay={0.24} className="mt-8 w-full">
          <AnimatePresence mode="wait">
            {state === 'success' ? (
              <motion.p
                key="success"
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                transition={{ duration: 0.4 }}
                className="flex items-center justify-center gap-2 font-display text-[22px] italic text-ivory"
              >
                <Check size={20} className="text-camel" /> Demo signup complete — no subscription created.
              </motion.p>
            ) : (
              <motion.form
                key="form"
                exit={{ opacity: 0 }}
                transition={{ duration: 0.4 }}
                onSubmit={submit}
                className="flex w-full flex-col gap-4 lg:flex-row lg:items-end lg:gap-6"
                noValidate
              >
                <motion.div
                  key={shakeKey}
                  animate={state === 'error' ? { x: [0, -6, 6, -6, 6, 0] } : { x: 0 }}
                  transition={{ duration: 0.4 }}
                  className="flex-1"
                >
                  <input
                    type="text"
                    value={value}
                    onChange={(e) => {
                      setValue(e.target.value)
                      if (state === 'error') setState('idle')
                    }}
                    placeholder="Your WhatsApp number or email"
                    aria-label="Your WhatsApp number or email"
                    className={`h-[52px] w-full border-b bg-transparent text-[15px] text-ivory placeholder:text-night-muted focus:outline-none transition-colors duration-300 ${
                      state === 'error' ? 'border-sale' : 'border-night-muted focus:border-camel'
                    }`}
                  />
                </motion.div>
                <button type="submit" className={`${btnPrimaryLight} w-full lg:w-auto`}>
                  Join the List
                </button>
              </motion.form>
            )}
          </AnimatePresence>
        </FadeUp>
        <FadeUp delay={0.32}>
          <p className="mt-4 text-[11px] text-night-muted">Demo form. Connect a mailing service to collect signups.</p>
        </FadeUp>
      </div>
    </section>
  )
}

/* ------------------------------------------------------------------ */
/* Section 9 — Visit teaser                                            */
/* ------------------------------------------------------------------ */

function VisitTeaser() {
  return (
    <section className="bg-ivory px-5 py-12 lg:px-12 lg:py-24" aria-label="Visit us">
      <div className="mx-auto grid max-w-[1280px] gap-8 lg:grid-cols-[45%_55%] lg:items-center lg:gap-16">
        <motion.div
          initial={{ clipPath: 'inset(0 0 100% 0)' }}
          whileInView={{ clipPath: 'inset(0 0 0% 0)' }}
          viewport={{ once: true, amount: 0.3 }}
          transition={{ duration: 0.8, ease: EASE_OUT }}
          className="aspect-[16/10] overflow-hidden rounded-[2px] lg:order-2"
        >
          <img
            src={`${import.meta.env.BASE_URL}contact-shop.jpg`}
            alt="Inside the Aster & Thread boutique"
            loading="lazy"
            className="h-full w-full object-cover"
          />
        </motion.div>
        <div className="lg:order-1">
          <SectionHeader eyebrow="In person" title="Or come say hello" />
          <FadeUp delay={0.16}>
            <p className="mt-4 max-w-[40ch] text-[15px] text-muted">
              14 Willow Lane, Old Town. Open Monday to Saturday, 10–8. Sunday, 12–6. Coffee’s always on.
            </p>
          </FadeUp>
          <FadeUp delay={0.24} className="mt-6">
            <Link to="/contact" className={btnTextLink}>
              Plan your visit
              <ArrowRight size={15} className="transition-transform duration-250 group-hover:translate-x-1" />
            </Link>
          </FadeUp>
        </div>
      </div>
    </section>
  )
}

/* ------------------------------------------------------------------ */

export default function Home() {
  return (
    <motion.div initial={{ opacity: 0 }} animate={{ opacity: 1 }} transition={{ duration: 0.3 }}>
      <Hero />
      <CategoryTiles />
      <NewArrivals />
      <LookbookBand />
      <Bestsellers />
      <InstagramFeed />
      <Testimonials />
      <Newsletter />
      <VisitTeaser />
    </motion.div>
  )
}
