import { createContext, useCallback, useContext, useMemo, useState } from 'react'
import type { ReactNode } from 'react'

// Simple wishlist + bag store (local state only — ordering happens via
// Instagram DM / WhatsApp, so no checkout logic lives here).

export interface BagItem {
  productId: string
  size?: string
  qty: number
}

interface StoreState {
  wishlist: string[]
  bag: BagItem[]
  bagOpen: boolean
  wishlistCount: number
  bagCount: number
  isWishlisted: (id: string) => boolean
  toggleWishlist: (id: string) => void
  addToBag: (productId: string, size?: string, qty?: number) => void
  removeFromBag: (productId: string, size?: string) => void
  setBagQty: (productId: string, size: string | undefined, qty: number) => void
  openBag: () => void
  closeBag: () => void
}

const StoreContext = createContext<StoreState | null>(null)

export function StoreProvider({ children }: { children: ReactNode }) {
  const [wishlist, setWishlist] = useState<string[]>([])
  const [bag, setBag] = useState<BagItem[]>([])
  const [bagOpen, setBagOpen] = useState(false)

  const isWishlisted = useCallback((id: string) => wishlist.includes(id), [wishlist])

  const toggleWishlist = useCallback((id: string) => {
    setWishlist((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]))
  }, [])

  const addToBag = useCallback((productId: string, size?: string, qty: number = 1) => {
    setBag((prev) => {
      const idx = prev.findIndex((i) => i.productId === productId && i.size === size)
      if (idx >= 0) {
        const next = [...prev]
        next[idx] = { ...next[idx], qty: next[idx].qty + qty }
        return next
      }
      return [...prev, { productId, size, qty }]
    })
    setBagOpen(true)
  }, [])

  const removeFromBag = useCallback((productId: string, size?: string) => {
    setBag((prev) => prev.filter((i) => !(i.productId === productId && i.size === size)))
  }, [])

  const setBagQty = useCallback((productId: string, size: string | undefined, qty: number) => {
    setBag((prev) =>
      qty <= 0
        ? prev.filter((i) => !(i.productId === productId && i.size === size))
        : prev.map((i) => (i.productId === productId && i.size === size ? { ...i, qty } : i)),
    )
  }, [])

  const openBag = useCallback(() => setBagOpen(true), [])
  const closeBag = useCallback(() => setBagOpen(false), [])

  const value = useMemo<StoreState>(
    () => ({
      wishlist,
      bag,
      bagOpen,
      wishlistCount: wishlist.length,
      bagCount: bag.reduce((n, i) => n + i.qty, 0),
      isWishlisted,
      toggleWishlist,
      addToBag,
      removeFromBag,
      setBagQty,
      openBag,
      closeBag,
    }),
    [wishlist, bag, bagOpen, isWishlisted, toggleWishlist, addToBag, removeFromBag, setBagQty, openBag, closeBag],
  )

  return <StoreContext.Provider value={value}>{children}</StoreContext.Provider>
}

export function useStore(): StoreState {
  const ctx = useContext(StoreContext)
  if (!ctx) throw new Error('useStore must be used inside <StoreProvider>')
  return ctx
}
