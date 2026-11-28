import type { ReactNode } from 'react'
import { FadeUp } from './Reveal'

/** Minimal styled placeholder for pages built by other agents. */
export default function PageStub({ eyebrow, title, children }: { eyebrow: string; title: string; children?: ReactNode }) {
  return (
    <section className="mx-auto flex min-h-[50dvh] max-w-[1280px] flex-col items-start justify-center px-5 py-24 lg:px-12">
      <FadeUp y={16} duration={0.5}>
        <span className="text-[12px] font-medium uppercase tracking-[0.12em] text-muted">{eyebrow}</span>
      </FadeUp>
      <FadeUp delay={0.08}>
        <h1 className="mt-3 font-display text-[30px] leading-tight text-ink lg:text-5xl">{title}</h1>
      </FadeUp>
      {children ? (
        <FadeUp delay={0.16} className="mt-4 max-w-[52ch] text-muted">
          {children}
        </FadeUp>
      ) : null}
    </section>
  )
}
