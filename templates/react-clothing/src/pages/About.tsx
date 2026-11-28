import { Link } from 'react-router'
import { Feather, Heart, Instagram, MapPin, ShieldCheck, Sparkles } from 'lucide-react'
import { FadeUp } from '@/components/Reveal'
import { INSTAGRAM_HANDLE, INSTAGRAM_URL } from '@/data/products'

export default function About() {
  return (
    <div className="bg-ivory pb-24 pt-8">
      {/* Hero Header */}
      <section className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <FadeUp>
          <div className="max-w-3xl">
            <span className="text-xs font-semibold uppercase tracking-[0.16em] text-camel">
              Our Story & Philosophy
            </span>
            <h1 className="mt-2 font-display text-4xl font-medium tracking-tight text-ink sm:text-5xl lg:text-6xl">
              Handpicked essentials built for <em className="font-serif italic font-normal">quiet everyday luxury.</em>
            </h1>
            <p className="mt-4 text-base leading-relaxed text-muted sm:text-lg">
              Aster & Thread began with a simple desire: clothes that feel like home. No loud logos, no artificial polyester blends, and no mass production lines.
            </p>
          </div>
        </FadeUp>
      </section>

      {/* Main Image Grid */}
      <section className="mx-auto mt-12 max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="grid grid-cols-1 gap-6 md:grid-cols-12">
          {/* Atelier Main */}
          <div className="relative aspect-[4/3] overflow-hidden rounded-[2px] border border-hairline md:col-span-7">
            <img
              src={`${import.meta.env.BASE_URL}about-atelier.jpg`}
              alt="Inside our atelier"
              className="h-full w-full object-cover"
            />
            <div className="absolute bottom-4 left-4 rounded-[2px] bg-surface/90 px-3 py-1.5 backdrop-blur-sm">
              <span className="text-[11px] font-medium text-ink">The Bangalore Atelier</span>
            </div>
          </div>

          {/* Founder & Storefront */}
          <div className="grid grid-cols-1 gap-6 sm:grid-cols-2 md:col-span-5 md:grid-cols-1">
            <div className="relative aspect-[16/10] overflow-hidden rounded-[2px] border border-hairline">
              <img
                src={`${import.meta.env.BASE_URL}about-founder.jpg`}
                alt="Co-founders inspecting fabrics"
                className="h-full w-full object-cover"
              />
              <div className="absolute bottom-3 left-3 rounded-[2px] bg-surface/90 px-3 py-1 backdrop-blur-sm">
                <span className="text-[11px] font-medium text-ink">Maya & Kabir, Founders</span>
              </div>
            </div>
            <div className="relative aspect-[16/10] overflow-hidden rounded-[2px] border border-hairline">
              <img
                src={`${import.meta.env.BASE_URL}about-storefront.jpg`}
                alt="Our boutique studio"
                className="h-full w-full object-cover"
              />
              <div className="absolute bottom-3 left-3 rounded-[2px] bg-surface/90 px-3 py-1 backdrop-blur-sm">
                <span className="text-[11px] font-medium text-ink">Showroom & Studio</span>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Brand Pillars / Philosophy */}
      <section className="mx-auto mt-24 max-w-7xl px-4 sm:px-6 lg:px-8">
        <FadeUp>
          <div className="text-center">
            <span className="text-xs font-semibold uppercase tracking-[0.16em] text-camel">
              How We Work
            </span>
            <h2 className="mt-2 font-display text-3xl font-medium tracking-tight text-ink sm:text-4xl">
              The Four Pillars of Aster & Thread
            </h2>
          </div>
        </FadeUp>

        <div className="mt-12 grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-4">
          <div className="rounded-[2px] border border-hairline bg-surface p-6">
            <Feather size={24} className="text-espresso" />
            <h3 className="mt-4 font-display text-xl font-medium text-ink">100% Natural Fibers</h3>
            <p className="mt-2 text-xs leading-relaxed text-muted">
              We work exclusively with washed European flax linen, organic unbleached cotton, and double-faced wool. Breathable and gentle on your skin.
            </p>
          </div>

          <div className="rounded-[2px] border border-hairline bg-surface p-6">
            <Sparkles size={24} className="text-espresso" />
            <h3 className="mt-4 font-display text-xl font-medium text-ink">Small Batch Runs</h3>
            <p className="mt-2 text-xs leading-relaxed text-muted">
              Each garment drop is limited to 20–50 hand-numbered pieces. We never over-produce or discount excess inventory into landfills.
            </p>
          </div>

          <div className="rounded-[2px] border border-hairline bg-surface p-6">
            <ShieldCheck size={24} className="text-espresso" />
            <h3 className="mt-4 font-display text-xl font-medium text-ink">Artisanal Tailoring</h3>
            <p className="mt-2 text-xs leading-relaxed text-muted">
              Finished with real horn buttons, clean French seams, and reinforced hems. Built to soften and look better with every wash and wear.
            </p>
          </div>

          <div className="rounded-[2px] border border-hairline bg-surface p-6">
            <Heart size={24} className="text-espresso" />
            <h3 className="mt-4 font-display text-xl font-medium text-ink">Direct IG Concierge</h3>
            <p className="mt-2 text-xs leading-relaxed text-muted">
              No robotic support. When you message us on Instagram or WhatsApp, you speak directly with our styling team who hand-verify your size.
            </p>
          </div>
        </div>
      </section>

      {/* Founder's Letter */}
      <section className="mx-auto mt-24 max-w-4xl px-4 sm:px-6">
        <div className="rounded-[2px] border border-hairline bg-surface p-8 sm:p-12 shadow-sm">
          <span className="text-xs font-semibold uppercase tracking-[0.14em] text-camel">
            A Note from the Founders
          </span>
          <h2 className="mt-2 font-display text-3xl font-medium text-ink">
            "Why we started selling via Instagram"
          </h2>
          <div className="mt-6 space-y-4 font-display text-base italic leading-relaxed text-ink/90 sm:text-lg">
            <p>
              When we founded Aster & Thread, we realized traditional e-commerce felt cold and distant. People were buying clothes from algorithms without ever talking to a human being.
            </p>
            <p>
              By sharing our daily atelier progress on Instagram and handling orders directly over DM, we formed real relationships with our customers. We know who wears our linen coats to Sunday morning coffee, and which dress was chosen for a beach wedding.
            </p>
            <p>
              Thank you for supporting slow fashion and keeping our independent workshop thriving.
            </p>
          </div>
          <div className="mt-8 flex items-center justify-between border-t border-hairline pt-6">
            <div>
              <p className="font-display text-lg font-medium text-ink">Maya & Kabir</p>
              <p className="text-xs text-muted">Co-Founders, Aster & Thread</p>
            </div>
            <a
              href={INSTAGRAM_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 text-xs font-medium text-espresso hover:underline"
            >
              <Instagram size={15} /> {INSTAGRAM_HANDLE}
            </a>
          </div>
        </div>
      </section>

      {/* Community CTA */}
      <section className="mx-auto mt-20 max-w-7xl px-4 text-center sm:px-6 lg:px-8">
        <div className="flex flex-col items-center">
          <MapPin size={24} className="text-espresso" />
          <h3 className="mt-2 font-display text-2xl font-medium text-ink">Visit Our Bangalore Studio</h3>
          <p className="mt-1 max-w-md text-xs text-muted">
            Drop by for coffee, try on sample sizes, and see the upcoming season fabric swatches before release.
          </p>
          <div className="mt-6 flex gap-4">
            <Link
              to="/contact"
              className="rounded-[2px] bg-espresso px-6 py-2.5 text-xs font-medium uppercase tracking-[0.12em] text-ivory hover:bg-ink"
            >
              Get Studio Address & Directions
            </Link>
          </div>
        </div>
      </section>
    </div>
  )
}
