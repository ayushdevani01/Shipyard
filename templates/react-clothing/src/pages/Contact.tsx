import { useState } from 'react'
import type { FormEvent } from 'react'
import { motion } from 'framer-motion'
import {
  Check,
  ChevronDown,
  Clock,
  Instagram,
  MapPin,
  MessageCircle,
  Send,
  Sparkles,
} from 'lucide-react'
import { FadeUp } from '@/components/Reveal'
import { INSTAGRAM_HANDLE, INSTAGRAM_URL, WHATSAPP_URL } from '@/data/products'

export default function Contact() {
  const [formSubmitted, setFormSubmitted] = useState(false)
  const [openFaq, setOpenFaq] = useState<number | null>(0)

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    setFormSubmitted(true)
  }

  const faqs = [
    {
      q: 'How do I place an order via Instagram DM?',
      a: 'Simply send a Direct Message to @aster.and.thread with the name or screenshot of the item you want, along with your size. Our team will immediately verify stock, answer any fit questions, and provide a secure payment link (UPI / Card) or confirm Cash on Delivery.',
    },
    {
      q: 'What is your shipping and delivery timeline?',
      a: 'All orders are dispatched from our Bangalore workshop within 24–48 hours. Express domestic shipping takes 2 to 4 business days. You will receive a courier tracking link as soon as your parcel leaves our studio.',
    },
    {
      q: 'What if the size doesn’t fit me perfectly?',
      a: 'We want you to love how your garment feels! If the size isn’t right, we offer hassle-free size exchanges within 7 days of delivery. We will arrange reverse pickup directly from your doorstep.',
    },
    {
      q: 'Do you offer custom sizing or sleeve hem adjustments?',
      a: 'Yes! Because every piece is hand-finished in our atelier, we offer complimentary length adjustments on trousers and coat sleeves. Just mention your height and preferred length when placing your order on Instagram DM.',
    },
  ]

  return (
    <div className="bg-ivory pb-24 pt-8">
      {/* Header */}
      <section className="mx-auto max-w-7xl px-4 sm:px-6 lg:px-8">
        <FadeUp>
          <div className="max-w-2xl">
            <span className="text-xs font-semibold uppercase tracking-[0.16em] text-camel">
              Get in Touch
            </span>
            <h1 className="mt-2 font-display text-4xl font-medium tracking-tight text-ink sm:text-5xl">
              We’d love to hear from you.
            </h1>
            <p className="mt-3 text-base leading-relaxed text-muted">
              Whether you have a question about sizing, want to check garment stock, or wish to place a custom order, we’re here to help.
            </p>
          </div>
        </FadeUp>
      </section>

      {/* Direct Contact Cards */}
      <section className="mx-auto mt-10 max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="grid grid-cols-1 gap-6 md:grid-cols-3">
          {/* Instagram Card */}
          <div className="flex flex-col justify-between rounded-[2px] border border-hairline bg-surface p-6 shadow-sm">
            <div>
              <div className="flex h-10 w-10 items-center justify-center rounded-full bg-pink-500/10 text-pink-600">
                <Instagram size={20} />
              </div>
              <h3 className="mt-4 font-display text-xl font-medium text-ink">Instagram DM</h3>
              <p className="mt-1 text-xs text-muted">
                Our primary ordering channel. Fast stock checks, live styling advice, and order placement.
              </p>
            </div>
            <div className="mt-6 pt-4 border-t border-hairline">
              <span className="text-[11px] font-medium text-camel block mb-2">Replies within 15 mins</span>
              <a
                href={INSTAGRAM_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-2 text-xs font-semibold uppercase tracking-[0.1em] text-espresso hover:underline"
              >
                Message {INSTAGRAM_HANDLE} →
              </a>
            </div>
          </div>

          {/* WhatsApp Card */}
          <div className="flex flex-col justify-between rounded-[2px] border border-hairline bg-surface p-6 shadow-sm">
            <div>
              <div className="flex h-10 w-10 items-center justify-center rounded-full bg-emerald-500/10 text-emerald-600">
                <MessageCircle size={20} />
              </div>
              <h3 className="mt-4 font-display text-xl font-medium text-ink">WhatsApp Concierge</h3>
              <p className="mt-1 text-xs text-muted">
                Chat directly with our atelier team for quick size confirmations and parcel tracking updates.
              </p>
            </div>
            <div className="mt-6 pt-4 border-t border-hairline">
              <span className="text-[11px] font-medium text-camel block mb-2">+1 (555) 120-1428</span>
              <a
                href={WHATSAPP_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-2 text-xs font-semibold uppercase tracking-[0.1em] text-emerald-700 hover:underline"
              >
                Start WhatsApp Chat →
              </a>
            </div>
          </div>

          {/* Atelier Visit Card */}
          <div className="flex flex-col justify-between rounded-[2px] border border-hairline bg-surface p-6 shadow-sm">
            <div>
              <div className="flex h-10 w-10 items-center justify-center rounded-full bg-espresso/10 text-espresso">
                <MapPin size={20} />
              </div>
              <h3 className="mt-4 font-display text-xl font-medium text-ink">Studio & Showroom</h3>
              <p className="mt-1 text-xs text-muted">
                42 Palm Grove Avenue, Indiranagar, Bangalore 560038.
              </p>
            </div>
            <div className="mt-6 pt-4 border-t border-hairline">
              <span className="text-[11px] font-medium text-muted flex items-center gap-1 mb-1">
                <Clock size={12} /> Mon – Sat: 11:00 AM – 7:00 PM
              </span>
              <span className="text-xs font-semibold text-ink">By appointment or walk-in</span>
            </div>
          </div>
        </div>
      </section>

      {/* Main Grid: Form + Store Photo */}
      <section className="mx-auto mt-16 max-w-7xl px-4 sm:px-6 lg:px-8">
        <div className="grid grid-cols-1 gap-10 lg:grid-cols-12">
          {/* Contact Form */}
          <div className="rounded-[2px] border border-hairline bg-surface p-8 shadow-sm lg:col-span-7">
            <span className="text-xs font-semibold uppercase tracking-[0.14em] text-camel">
              Direct Message
            </span>
            <h2 className="mt-1 font-display text-2xl font-medium text-ink">Send Us an Inquiry</h2>
            <p className="mt-1 text-xs text-muted">
              Demo form — connect a messaging service to receive inquiries.
            </p>

            {formSubmitted ? (
              <motion.div
                initial={{ opacity: 0, scale: 0.95 }}
                animate={{ opacity: 1, scale: 1 }}
                className="mt-8 rounded-[2px] border border-emerald-800/20 bg-emerald-950/10 p-6 text-center"
              >
                <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-emerald-600 text-ivory">
                  <Check size={24} />
                </div>
                <h3 className="mt-3 font-display text-xl font-medium text-ink">Demo inquiry complete</h3>
                <p className="mt-1 text-xs text-muted">
                  This preview did not send a message. Connect your backend to enable delivery.
                </p>
                <button
                  onClick={() => setFormSubmitted(false)}
                  className="mt-4 text-xs font-medium uppercase tracking-[0.1em] text-espresso underline hover:text-ink"
                >
                  Send another message
                </button>
              </motion.div>
            ) : (
              <form onSubmit={handleSubmit} className="mt-6 space-y-4">
                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                  <div>
                    <label className="text-[11px] font-medium uppercase tracking-[0.1em] text-muted">
                      Your Name *
                    </label>
                    <input
                      type="text"
                      required
                      placeholder="e.g. Ananya Sharma"
                      className="mt-1.5 w-full rounded-[2px] border border-hairline bg-ivory/50 px-3.5 py-2.5 text-xs text-ink placeholder-muted/60 focus:border-espresso focus:outline-none"
                    />
                  </div>
                  <div>
                    <label className="text-[11px] font-medium uppercase tracking-[0.1em] text-muted">
                      Email or Phone *
                    </label>
                    <input
                      type="text"
                      required
                      placeholder="e.g. ananya@gmail.com or WhatsApp number"
                      className="mt-1.5 w-full rounded-[2px] border border-hairline bg-ivory/50 px-3.5 py-2.5 text-xs text-ink placeholder-muted/60 focus:border-espresso focus:outline-none"
                    />
                  </div>
                </div>

                <div>
                  <label className="text-[11px] font-medium uppercase tracking-[0.1em] text-muted">
                    Topic
                  </label>
                  <select className="mt-1.5 w-full rounded-[2px] border border-hairline bg-ivory/50 px-3.5 py-2.5 text-xs text-ink focus:border-espresso focus:outline-none">
                    <option>Instagram Order Inquiry</option>
                    <option>Size & Fit Guidance</option>
                    <option>Length Adjustment / Customization</option>
                    <option>Returns & Size Exchange</option>
                    <option>General Question</option>
                  </select>
                </div>

                <div>
                  <label className="text-[11px] font-medium uppercase tracking-[0.1em] text-muted">
                    Message *
                  </label>
                  <textarea
                    required
                    rows={4}
                    placeholder="Tell us what piece you’re looking at or ask any questions..."
                    className="mt-1.5 w-full rounded-[2px] border border-hairline bg-ivory/50 px-3.5 py-2.5 text-xs text-ink placeholder-muted/60 focus:border-espresso focus:outline-none"
                  />
                </div>

                <button
                  type="submit"
                  className="inline-flex w-full items-center justify-center gap-2 rounded-[2px] bg-espresso py-3 text-xs font-medium uppercase tracking-[0.12em] text-ivory transition-colors hover:bg-ink sm:w-auto sm:px-8"
                >
                  <Send size={14} /> Send Inquiry
                </button>
              </form>
            )}
          </div>

          {/* Store Photo & Info */}
          <div className="flex flex-col justify-between space-y-6 lg:col-span-5">
            <div className="relative aspect-[4/3] overflow-hidden rounded-[2px] border border-hairline">
              <img
                src={`${import.meta.env.BASE_URL}contact-shop.jpg`}
                alt="Storefront entrance"
                className="h-full w-full object-cover"
              />
            </div>

            <div className="rounded-[2px] border border-hairline bg-surface p-6 shadow-sm">
              <div className="flex items-center gap-2">
                <Sparkles size={18} className="text-camel" />
                <h3 className="font-display text-lg font-medium text-ink">Prefer Ordering on Instagram?</h3>
              </div>
              <p className="mt-2 text-xs leading-relaxed text-muted">
                90% of our customers prefer ordering directly via Instagram DM. It's fast, friendly, and allows us to double-check your measurements before packing your order.
              </p>
              <a
                href={INSTAGRAM_URL}
                target="_blank"
                rel="noopener noreferrer"
                className="mt-4 inline-flex items-center gap-2 rounded-[2px] bg-ink px-4 py-2 text-xs font-medium uppercase tracking-[0.1em] text-ivory hover:bg-espresso"
              >
                <Instagram size={14} /> Open @aster.and.thread on Instagram
              </a>
            </div>
          </div>
        </div>
      </section>

      {/* FAQ Section */}
      <section className="mx-auto mt-24 max-w-4xl px-4 sm:px-6">
        <FadeUp>
          <div className="text-center">
            <span className="text-xs font-semibold uppercase tracking-[0.16em] text-camel">
              Got Questions?
            </span>
            <h2 className="mt-2 font-display text-3xl font-medium tracking-tight text-ink">
              Frequently Asked Questions
            </h2>
          </div>
        </FadeUp>

        <div className="mt-10 divide-y divide-hairline rounded-[2px] border border-hairline bg-surface shadow-sm">
          {faqs.map((faq, idx) => (
            <div key={idx} className="p-5">
              <button
                onClick={() => setOpenFaq(openFaq === idx ? null : idx)}
                className="flex w-full items-center justify-between text-left font-display text-lg font-medium text-ink focus:outline-none"
              >
                <span>{faq.q}</span>
                <ChevronDown
                  size={18}
                  className={`text-muted transition-transform duration-200 ${
                    openFaq === idx ? 'rotate-180 text-espresso' : ''
                  }`}
                />
              </button>
              {openFaq === idx && (
                <motion.p
                  initial={{ opacity: 0, height: 0 }}
                  animate={{ opacity: 1, height: 'auto' }}
                  exit={{ opacity: 0, height: 0 }}
                  className="mt-3 text-xs leading-relaxed text-muted"
                >
                  {faq.a}
                </motion.p>
              )}
            </div>
          ))}
        </div>
      </section>
    </div>
  )
}
