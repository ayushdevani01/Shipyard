// Shared button class recipes (design.md §5.7). Compose with cn().

export const btnPrimary =
  'inline-flex h-[52px] lg:h-12 items-center justify-center gap-2 rounded-[2px] bg-espresso px-7 text-[13px] font-medium uppercase tracking-[0.1em] text-ivory transition-colors duration-250 hover:bg-ink active:scale-[0.97]'

/** Inverted primary for dark (night) sections. */
export const btnPrimaryLight =
  'inline-flex h-[52px] lg:h-12 items-center justify-center gap-2 rounded-[2px] bg-ivory px-7 text-[13px] font-medium uppercase tracking-[0.1em] text-ink transition-colors duration-250 hover:bg-camel active:scale-[0.97]'

export const btnGhost =
  'inline-flex h-[52px] lg:h-12 items-center justify-center gap-2 rounded-[2px] border border-ink px-7 text-[13px] font-medium uppercase tracking-[0.1em] text-ink transition-colors duration-250 hover:bg-ink hover:text-ivory active:scale-[0.97]'

export const btnTextLink =
  'group inline-flex items-center gap-1.5 text-[13px] font-medium uppercase tracking-[0.1em] text-ink underline underline-offset-4 transition-colors hover:text-espresso'

export const eyebrowCls = 'text-[12px] lg:text-[13px] font-medium uppercase tracking-[0.12em] text-muted'
