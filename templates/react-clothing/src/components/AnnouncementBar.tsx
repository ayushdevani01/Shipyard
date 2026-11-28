import { useState } from 'react'
import { AnimatePresence, motion } from 'framer-motion'
import { X } from 'lucide-react'
import { EASE_OUT } from './Reveal'

const MESSAGES = [
  'Free local delivery over $75',
  'New drop — Autumn Edit',
  'DM us on Instagram to order',
]

// Marquee strip: messages repeat enough times to fill any viewport twice.
function MarqueeRun() {
  const seq = [...MESSAGES, ...MESSAGES, ...MESSAGES, ...MESSAGES]
  return (
    <div className="flex shrink-0 items-center">
      {seq.map((m, i) => (
        <span key={i} className="flex items-center whitespace-nowrap">
          <span className="px-6">{m}</span>
          <span className="text-camel" aria-hidden>
            ·
          </span>
        </span>
      ))}
    </div>
  )
}

/** 5.1 Announcement bar — 36px, night bg, dismissible (session memory), marquee. */
export default function AnnouncementBar() {
  const [visible, setVisible] = useState(() => {
    try { return sessionStorage.getItem('at-announce-dismissed') !== '1' }
    catch { return true } // Sandboxed starter previews do not have storage access.
  })

  const dismiss = () => {
    try { sessionStorage.setItem('at-announce-dismissed', '1') }
    catch { /* Dismissal still works without persistent storage. */ }
    setVisible(false)
  }

  return (
    <AnimatePresence initial={false}>
      {visible && (
        <motion.div
          initial={{ height: 0, opacity: 0 }}
          animate={{ height: 36, opacity: 1 }}
          exit={{ height: 0, opacity: 0 }}
          transition={{ duration: 0.4, delay: 0.2, ease: EASE_OUT }}
          className="relative z-[60] overflow-hidden bg-night text-night-text"
        >
          <div className="group flex h-9 items-center">
            <div className="flex min-w-0 flex-1 overflow-hidden" aria-live="off">
              <div className="flex animate-marquee group-hover:[animation-play-state:paused] group-active:[animation-play-state:paused]">
                <MarqueeRun />
                <MarqueeRun />
              </div>
            </div>
            <span className="sr-only">{MESSAGES.join('. ')}</span>
            <button
              onClick={dismiss}
              aria-label="Dismiss announcement"
              className="mr-1 flex h-9 w-9 shrink-0 items-center justify-center text-night-muted transition-colors hover:text-night-text"
            >
              <X size={14} />
            </button>
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  )
}
