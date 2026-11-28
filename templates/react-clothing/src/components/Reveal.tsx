import { motion, useReducedMotion } from 'framer-motion'
import type { ReactNode } from 'react'

// Shared reveal primitives (Framer Motion) implementing design.md §4.
// Easing: fabric settling — quick start, soft land.

export const EASE_OUT = [0.22, 1, 0.36, 1] as [number, number, number, number]
export const EASE_IN_OUT = [0.65, 0, 0.35, 1] as [number, number, number, number]

interface FadeUpProps {
  children: ReactNode
  delay?: number
  y?: number
  duration?: number
  className?: string
  /** viewport amount 0..1 */
  amount?: number
}

/** Standard entrance: slide up + fade, once, on scroll into view. */
export function FadeUp({ children, delay = 0, y = 28, duration = 0.6, className, amount = 0.2 }: FadeUpProps) {
  const reduce = useReducedMotion()
  return (
    <motion.div
      className={className}
      initial={reduce ? { opacity: 0 } : { opacity: 0, y }}
      whileInView={{ opacity: 1, y: 0 }}
      viewport={{ once: true, amount }}
      transition={{ duration: reduce ? 0.2 : duration, delay, ease: EASE_OUT }}
    >
      {children}
    </motion.div>
  )
}

/** Section header pattern (5.10): eyebrow 80ms ahead of heading. */
export function SectionHeader({
  eyebrow,
  title,
  link,
  align = 'left',
  dark = false,
  className = '',
}: {
  eyebrow: string
  title: ReactNode
  link?: ReactNode
  align?: 'left' | 'center'
  dark?: boolean
  className?: string
}) {
  const alignCls = align === 'center' ? 'text-center items-center' : 'text-left items-start'
  return (
    <div className={`flex flex-col gap-3 ${alignCls} ${className}`}>
      <FadeUp y={16} duration={0.5}>
        <span
          className={`text-[12px] lg:text-[13px] font-medium uppercase tracking-[0.12em] ${
            dark ? 'text-camel' : 'text-muted'
          }`}
        >
          {eyebrow}
        </span>
      </FadeUp>
      <FadeUp delay={0.08} y={28} duration={0.6} className="w-full">
        <div className={`flex w-full items-end gap-6 ${align === 'center' ? 'justify-center' : 'justify-between'}`}>
          <h2
            className={`font-display text-[26px] lg:text-4xl leading-[1.15] text-balance ${
              dark ? 'text-night-text' : 'text-ink'
            }`}
          >
            {title}
          </h2>
          {link ? <div className="hidden shrink-0 lg:block">{link}</div> : null}
        </div>
      </FadeUp>
    </div>
  )
}

/** Masked word-by-word reveal for hero headlines and pull quotes. */
export function SplitWords({
  text,
  className = '',
  delay = 0,
  stagger = 0.06,
  once = true,
  amount = 0.7,
}: {
  text: string
  className?: string
  delay?: number
  stagger?: number
  once?: boolean
  amount?: number
}) {
  const reduce = useReducedMotion()
  const words = text.split(' ')
  return (
    <motion.span
      className={className}
      initial="hidden"
      whileInView="show"
      viewport={{ once, amount }}
      variants={{
        hidden: {},
        show: { transition: { staggerChildren: reduce ? 0 : stagger, delayChildren: delay } },
      }}
      aria-label={text}
    >
      {words.map((w, i) => (
        <span key={i} className="inline-block overflow-hidden pb-[0.08em] -mb-[0.08em] align-bottom" aria-hidden>
          <motion.span
            className="inline-block will-change-transform"
            variants={{
              hidden: reduce ? { opacity: 0 } : { y: '110%' },
              show: { y: 0, opacity: 1, transition: { duration: 0.7, ease: EASE_OUT } },
            }}
          >
            {w}
          </motion.span>
          {i < words.length - 1 ? <span>&nbsp;</span> : null}
        </span>
      ))}
    </motion.span>
  )
}

/** Ken-burns-out image reveal: scale 1.06 → 1 over 900ms inside overflow-hidden frame. */
export function RevealImage({
  src,
  alt,
  className = '',
  imgClassName = '',
  delay = 0,
  eager = false,
}: {
  src: string
  alt: string
  className?: string
  imgClassName?: string
  delay?: number
  eager?: boolean
}) {
  const reduce = useReducedMotion()
  return (
    <div className={`overflow-hidden ${className}`}>
      <motion.img
        src={src}
        alt={alt}
        loading={eager ? 'eager' : 'lazy'}
        fetchPriority={eager ? 'high' : 'auto'}
        className={`h-full w-full object-cover ${imgClassName}`}
        initial={reduce ? { opacity: 0 } : { scale: 1.06, opacity: 0.6 }}
        whileInView={{ scale: 1, opacity: 1 }}
        viewport={{ once: true, amount: 0.2 }}
        transition={{ duration: reduce ? 0.2 : 0.9, delay, ease: EASE_OUT }}
      />
    </div>
  )
}
