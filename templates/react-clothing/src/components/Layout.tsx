import { useEffect, useRef } from 'react'
import type { ReactNode } from 'react'
import { useLocation } from 'react-router'
import Lenis from 'lenis'
import AnnouncementBar from './AnnouncementBar'
import Navbar from './Navbar'
import Footer from './Footer'
import BottomNav from './BottomNav'
import BagDrawer from './BagDrawer'
import { useStore } from '@/hooks/useStore'

/**
 * Shared site chrome: announcement bar, sticky navbar (in normal flow — pages
 * never compensate for nav height), footer, mobile bottom nav, bag drawer,
 * Lenis smooth scroll. Children pattern: Layout wraps <Routes> in App.tsx.
 */
export default function Layout({ children }: { children: ReactNode }) {
  const { pathname, search } = useLocation()
  const { bagOpen } = useStore()
  const lenisRef = useRef<Lenis | null>(null)

  // Lenis smooth scroll (design.md §4) — disabled with reduced motion.
  useEffect(() => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const lenis = new Lenis({ lerp: 0.1, wheelMultiplier: 0.9 })
    lenisRef.current = lenis
    let raf = 0
    const loop = (time: number) => {
      lenis.raf(time)
      raf = requestAnimationFrame(loop)
    }
    raf = requestAnimationFrame(loop)
    return () => {
      cancelAnimationFrame(raf)
      lenis.destroy()
      lenisRef.current = null
    }
  }, [])

  // Lock smooth scroll while the bag sheet is open.
  useEffect(() => {
    const lenis = lenisRef.current
    if (!lenis) return
    if (bagOpen) lenis.stop()
    else lenis.start()
  }, [bagOpen])

  // Scroll to top on route change.
  useEffect(() => {
    lenisRef.current?.scrollTo(0, { immediate: true })
    window.scrollTo(0, 0)
  }, [pathname])

  return (
    <div className="flex min-h-[100dvh] flex-col bg-ivory">
      <AnnouncementBar />
      <Navbar key={pathname + search} />
      <main className="flex-1">{children}</main>
      <Footer />
      {/* spacer so the fixed bottom nav never covers footer content on mobile */}
      <div className="h-16 pb-[env(safe-area-inset-bottom)] lg:hidden" aria-hidden />
      <BottomNav />
      <BagDrawer />
    </div>
  )
}
