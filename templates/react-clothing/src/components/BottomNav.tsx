import { Link, useLocation } from 'react-router'
import { motion } from 'framer-motion'
import { Heart, Home, ShoppingBag, Store } from 'lucide-react'
import { useStore } from '@/hooks/useStore'

// 5.4 Mobile bottom navigation — fixed 64px, mobile only (hidden lg:).
export default function BottomNav() {
  const { pathname } = useLocation()
  const { wishlistCount, bagCount, openBag } = useStore()

  const items = [
    { to: '/', label: 'Home', icon: Home, active: pathname === '/' },
    { to: '/shop', label: 'Shop', icon: Store, active: pathname.startsWith('/shop') },
    {
      to: '/shop?view=wishlist',
      label: 'Wishlist',
      icon: Heart,
      active: false,
      badge: wishlistCount,
    },
  ]

  return (
    <nav
      className="fixed inset-x-0 bottom-0 z-50 border-t border-hairline bg-surface pb-[env(safe-area-inset-bottom)] lg:hidden"
      aria-label="Primary"
    >
      <div className="grid h-16 grid-cols-4">
        {items.map((item) => {
          const Icon = item.icon
          return (
            <motion.div key={item.label} whileTap={{ scale: 0.94 }}>
              <Link
                to={item.to}
                className={`relative flex h-16 flex-col items-center justify-center gap-1 transition-colors ${
                  item.active ? 'text-espresso' : 'text-muted'
                }`}
              >
                <motion.span
                  animate={{ y: item.active ? -2 : 0 }}
                  transition={{ duration: 0.25 }}
                  className="relative"
                >
                  <Icon size={22} strokeWidth={1.6} />
                  {item.badge ? (
                    <span className="tabular absolute -right-2 -top-1.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-espresso px-1 text-[10px] font-medium text-ivory">
                      {item.badge}
                    </span>
                  ) : null}
                </motion.span>
                <span
                  className={`text-[10px] font-medium uppercase tracking-[0.08em] transition-opacity duration-250 ${
                    item.active ? 'opacity-100' : 'opacity-80'
                  }`}
                >
                  {item.label}
                </span>
              </Link>
            </motion.div>
          )
        })}
        <motion.div whileTap={{ scale: 0.94 }}>
          <button
            onClick={openBag}
            className="relative flex h-16 w-full flex-col items-center justify-center gap-1 text-muted transition-colors active:text-espresso"
            aria-label={`Open bag, ${bagCount} items`}
          >
            <span className="relative">
              <ShoppingBag size={22} strokeWidth={1.6} />
              {bagCount > 0 && (
                <motion.span
                  key={bagCount}
                  initial={{ scale: 1.3 }}
                  animate={{ scale: 1 }}
                  className="tabular absolute -right-2 -top-1.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-espresso px-1 text-[10px] font-medium text-ivory"
                >
                  {bagCount}
                </motion.span>
              )}
            </span>
            <span className="text-[10px] font-medium uppercase tracking-[0.08em] opacity-80">Bag</span>
          </button>
        </motion.div>
      </div>
    </nav>
  )
}
