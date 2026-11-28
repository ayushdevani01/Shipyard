import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router'
import { AnimatePresence, motion } from 'framer-motion'
import { Filter, RotateCcw, Search, SlidersHorizontal, X } from 'lucide-react'
import ProductCard from '@/components/ProductCard'
import { FadeUp } from '@/components/Reveal'
import { products, type Badge, type Category } from '@/data/products'

type SortOption = 'featured' | 'price-asc' | 'price-desc' | 'name-asc'

export default function Shop() {
  const [searchParams, setSearchParams] = useSearchParams()

  const categoryParam = (searchParams.get('category') as Category | 'all') || 'all'
  const badgeParam = (searchParams.get('badge') as Badge | 'all') || 'all'
  const queryParam = searchParams.get('q') || ''

  const [categoryFilter, setCategoryFilter] = useState<Category | 'all'>(categoryParam)
  const [badgeFilter, setBadgeFilter] = useState<Badge | 'all'>(badgeParam)
  const [searchQuery, setSearchQuery] = useState(queryParam)
  const [maxPrice, setMaxPrice] = useState<number>(200)
  const [sortBy, setSortBy] = useState<SortOption>('featured')
  const [mobileFiltersOpen, setMobileFiltersOpen] = useState(false)

  // Update query params when user selects category or badge
  const handleCategoryChange = (cat: Category | 'all') => {
    setCategoryFilter(cat)
    const newParams = new URLSearchParams(searchParams)
    if (cat === 'all') newParams.delete('category')
    else newParams.set('category', cat)
    setSearchParams(newParams)
  }

  const handleBadgeChange = (badge: Badge | 'all') => {
    setBadgeFilter(badge)
    const newParams = new URLSearchParams(searchParams)
    if (badge === 'all') newParams.delete('badge')
    else newParams.set('badge', badge)
    setSearchParams(newParams)
  }

  const handleSearchChange = (query: string) => {
    setSearchQuery(query)
    const newParams = new URLSearchParams(searchParams)
    if (!query) newParams.delete('q')
    else newParams.set('q', query)
    setSearchParams(newParams)
  }

  const clearAllFilters = () => {
    setCategoryFilter('all')
    setBadgeFilter('all')
    setSearchQuery('')
    setMaxPrice(200)
    setSortBy('featured')
    setSearchParams(new URLSearchParams())
  }

  const activeFilterCount = useMemo(() => {
    let count = 0
    if (categoryFilter !== 'all') count++
    if (badgeFilter !== 'all') count++
    if (searchQuery.trim() !== '') count++
    if (maxPrice < 200) count++
    return count
  }, [categoryFilter, badgeFilter, searchQuery, maxPrice])

  const filteredProducts = useMemo(() => {
    return products
      .filter((p) => {
        if (categoryFilter !== 'all' && p.category !== categoryFilter) return false
        if (badgeFilter !== 'all' && p.badge !== badgeFilter) return false
        if (p.price > maxPrice) return false
        if (searchQuery.trim()) {
          const q = searchQuery.toLowerCase()
          const matchName = p.name.toLowerCase().includes(q)
          const matchDesc = p.description.toLowerCase().includes(q)
          const matchCat = p.category.toLowerCase().includes(q)
          if (!matchName && !matchDesc && !matchCat) return false
        }
        return true
      })
      .sort((a, b) => {
        if (sortBy === 'price-asc') return a.price - b.price
        if (sortBy === 'price-desc') return b.price - a.price
        if (sortBy === 'name-asc') return a.name.localeCompare(b.name)
        return 0 // featured defaults to array order
      })
  }, [categoryFilter, badgeFilter, maxPrice, searchQuery, sortBy])

  return (
    <div className="pb-24 pt-8">
      {/* Header */}
      <section className="px-4 sm:px-6 lg:px-8">
        <div className="mx-auto max-w-7xl">
          <FadeUp>
            <div className="flex flex-col md:flex-row md:items-end md:justify-between">
              <div>
                <span className="text-[12px] font-medium uppercase tracking-[0.14em] text-camel">
                  Full Catalog
                </span>
                <h1 className="mt-1 font-display text-4xl font-medium tracking-tight text-ink lg:text-5xl">
                  The Shop
                </h1>
                <p className="mt-2 max-w-xl text-[15px] leading-relaxed text-muted">
                  Timeless garments made with natural flax, soft wool, and organic cottons. Designed to be lived in.
                </p>
              </div>

              {/* Search input */}
              <div className="relative mt-6 w-full max-w-xs md:mt-0">
                <Search
                  size={18}
                  className="pointer-events-none absolute left-3 top.1/2 top-1/2 -translate-y-1/2 text-muted"
                />
                <input
                  type="text"
                  placeholder="Search styles..."
                  value={searchQuery}
                  onChange={(e) => handleSearchChange(e.target.value)}
                  className="w-full rounded-[2px] border border-hairline bg-surface py-2.5 pl-10 pr-9 text-sm text-ink placeholder-muted/60 transition-colors focus:border-espresso focus:outline-none"
                />
                {searchQuery && (
                  <button
                    onClick={() => handleSearchChange('')}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-muted hover:text-ink"
                    aria-label="Clear search"
                  >
                    <X size={16} />
                  </button>
                )}
              </div>
            </div>
          </FadeUp>
        </div>
      </section>

      {/* Desktop & Mobile Control Bar */}
      <section className="sticky top-14 z-30 mt-8 border-y border-hairline bg-ivory/90 backdrop-blur-md">
        <div className="mx-auto flex max-w-7xl items-center justify-between px-4 py-3 sm:px-6 lg:px-8">
          {/* Category Tabs (Desktop) */}
          <div className="hidden items-center space-x-1 lg:flex">
            {(['all', 'women', 'men', 'boys', 'girls'] as const).map((cat) => (
              <button
                key={cat}
                onClick={() => handleCategoryChange(cat)}
                className={`rounded-[2px] px-3 py-1.5 text-xs font-medium uppercase tracking-[0.1em] transition-colors ${
                  categoryFilter === cat
                    ? 'bg-ink text-ivory'
                    : 'text-muted hover:bg-hairline/60 hover:text-ink'
                }`}
              >
                {cat === 'all' ? 'All Pieces' : cat}
              </button>
            ))}
          </div>

          {/* Mobile Filter Button */}
          <button
            onClick={() => setMobileFiltersOpen(true)}
            className="flex items-center gap-2 rounded-[2px] border border-hairline bg-surface px-3.5 py-2 text-xs font-medium uppercase tracking-[0.08em] text-ink lg:hidden"
          >
            <SlidersHorizontal size={15} />
            <span>Filters</span>
            {activeFilterCount > 0 && (
              <span className="flex h-5 w-5 items-center justify-center rounded-full bg-espresso text-[11px] font-semibold text-ivory">
                {activeFilterCount}
              </span>
            )}
          </button>

          {/* Badge Filter Pills (Desktop) */}
          <div className="hidden items-center space-x-2 lg:flex">
            {(['all', 'New', 'Bestseller', 'Sale'] as const).map((b) => (
              <button
                key={b}
                onClick={() => handleBadgeChange(b)}
                className={`rounded-full px-3 py-1 text-xs font-medium transition-colors ${
                  badgeFilter === b
                    ? 'bg-espresso text-ivory'
                    : 'border border-hairline bg-surface text-muted hover:border-ink hover:text-ink'
                }`}
              >
                {b === 'all' ? 'All Badges' : b}
              </button>
            ))}
          </div>

          {/* Sort Selector */}
          <div className="flex items-center gap-2">
            <span className="hidden text-xs text-muted sm:inline">Sort:</span>
            <select
              value={sortBy}
              onChange={(e) => setSortBy(e.target.value as SortOption)}
              className="rounded-[2px] border border-hairline bg-surface py-2 pl-3 pr-8 text-xs font-medium text-ink focus:border-espresso focus:outline-none"
            >
              <option value="featured">Featured</option>
              <option value="price-asc">Price: Low to High</option>
              <option value="price-desc">Price: High to Low</option>
              <option value="name-asc">Name: A to Z</option>
            </select>
          </div>
        </div>
      </section>

      {/* Active Filter Chips */}
      {activeFilterCount > 0 && (
        <div className="mx-auto max-w-7xl px-4 pt-4 sm:px-6 lg:px-8">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs font-medium text-muted">Active:</span>
            {categoryFilter !== 'all' && (
              <span className="inline-flex items-center gap-1 rounded-full border border-hairline bg-surface px-3 py-1 text-xs text-ink">
                Category: <strong className="capitalize">{categoryFilter}</strong>
                <button onClick={() => handleCategoryChange('all')} className="hover:text-espresso">
                  <X size={13} />
                </button>
              </span>
            )}
            {badgeFilter !== 'all' && (
              <span className="inline-flex items-center gap-1 rounded-full border border-hairline bg-surface px-3 py-1 text-xs text-ink">
                Badge: <strong>{badgeFilter}</strong>
                <button onClick={() => handleBadgeChange('all')} className="hover:text-espresso">
                  <X size={13} />
                </button>
              </span>
            )}
            {searchQuery && (
              <span className="inline-flex items-center gap-1 rounded-full border border-hairline bg-surface px-3 py-1 text-xs text-ink">
                Search: "{searchQuery}"
                <button onClick={() => handleSearchChange('')} className="hover:text-espresso">
                  <X size={13} />
                </button>
              </span>
            )}
            {maxPrice < 200 && (
              <span className="inline-flex items-center gap-1 rounded-full border border-hairline bg-surface px-3 py-1 text-xs text-ink">
                Under <strong>${maxPrice}</strong>
                <button onClick={() => setMaxPrice(200)} className="hover:text-espresso">
                  <X size={13} />
                </button>
              </span>
            )}

            <button
              onClick={clearAllFilters}
              className="inline-flex items-center gap-1 text-xs font-medium text-espresso underline hover:text-ink"
            >
              <RotateCcw size={12} /> Clear all
            </button>
          </div>
        </div>
      )}

      {/* Main Content Area */}
      <section className="mx-auto max-w-7xl px-4 pt-6 sm:px-6 lg:px-8">
        <div className="flex items-center justify-between pb-4">
          <p className="text-xs font-medium uppercase tracking-[0.1em] text-muted">
            Showing {filteredProducts.length} {filteredProducts.length === 1 ? 'item' : 'items'}
          </p>
        </div>

        {/* Product Grid */}
        {filteredProducts.length > 0 ? (
          <div className="grid grid-cols-2 gap-x-3 gap-y-6 sm:grid-cols-3 md:gap-x-5 lg:grid-cols-4">
            {filteredProducts.map((product) => (
              <ProductCard key={product.id} product={product} />
            ))}
          </div>
        ) : (
          <div className="my-16 flex flex-col items-center justify-center text-center">
            <div className="flex h-16 w-16 items-center justify-center rounded-full bg-hairline/40 text-muted">
              <Filter size={24} />
            </div>
            <h3 className="mt-4 font-display text-xl font-medium text-ink">No products found</h3>
            <p className="mt-1 max-w-sm text-sm text-muted">
              We couldn't find any products matching your current filters. Try relaxing your filters or clearing search.
            </p>
            <button
              onClick={clearAllFilters}
              className="mt-6 rounded-[2px] bg-espresso px-6 py-2.5 text-xs font-medium uppercase tracking-[0.1em] text-ivory transition-colors hover:bg-ink"
            >
              Reset All Filters
            </button>
          </div>
        )}
      </section>

      {/* Mobile Filter Drawer Modal */}
      <AnimatePresence>
        {mobileFiltersOpen && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            className="fixed inset-0 z-50 flex items-end bg-night/50 backdrop-blur-sm lg:hidden"
            onClick={() => setMobileFiltersOpen(false)}
          >
            <motion.div
              initial={{ y: '100%' }}
              animate={{ y: 0 }}
              exit={{ y: '100%' }}
              transition={{ type: 'spring', damping: 25, stiffness: 250 }}
              onClick={(e) => e.stopPropagation()}
              className="max-h-[85vh] w-full overflow-y-auto rounded-t-2xl bg-surface p-6 shadow-xl"
            >
              <div className="flex items-center justify-between border-b border-hairline pb-4">
                <h3 className="font-display text-xl font-medium text-ink">Filters</h3>
                <button
                  onClick={() => setMobileFiltersOpen(false)}
                  className="rounded-full p-1 text-muted hover:text-ink"
                  aria-label="Close filters"
                >
                  <X size={20} />
                </button>
              </div>

              {/* Filter sections */}
              <div className="space-y-6 py-6">
                {/* Category filter */}
                <div>
                  <label className="text-xs font-medium uppercase tracking-[0.1em] text-muted">
                    Category
                  </label>
                  <div className="mt-3 flex flex-wrap gap-2">
                    {(['all', 'women', 'men', 'boys', 'girls'] as const).map((cat) => (
                      <button
                        key={cat}
                        onClick={() => handleCategoryChange(cat)}
                        className={`rounded-[2px] border px-4 py-2 text-xs font-medium uppercase tracking-[0.08em] transition-colors ${
                          categoryFilter === cat
                            ? 'border-ink bg-ink text-ivory'
                            : 'border-hairline bg-surface text-ink hover:border-ink'
                        }`}
                      >
                        {cat === 'all' ? 'All' : cat}
                      </button>
                    ))}
                  </div>
                </div>

                {/* Badge filter */}
                <div>
                  <label className="text-xs font-medium uppercase tracking-[0.1em] text-muted">
                    Collection / Tag
                  </label>
                  <div className="mt-3 flex flex-wrap gap-2">
                    {(['all', 'New', 'Bestseller', 'Sale'] as const).map((b) => (
                      <button
                        key={b}
                        onClick={() => handleBadgeChange(b)}
                        className={`rounded-full border px-4 py-1.5 text-xs font-medium transition-colors ${
                          badgeFilter === b
                            ? 'border-espresso bg-espresso text-ivory'
                            : 'border-hairline bg-surface text-ink hover:border-espresso'
                        }`}
                      >
                        {b === 'all' ? 'All Badges' : b}
                      </button>
                    ))}
                  </div>
                </div>

                {/* Max Price Range */}
                <div>
                  <div className="flex items-center justify-between">
                    <label className="text-xs font-medium uppercase tracking-[0.1em] text-muted">
                      Max Price
                    </label>
                    <span className="text-sm font-semibold text-ink">${maxPrice}</span>
                  </div>
                  <input
                    type="range"
                    min="25"
                    max="200"
                    step="5"
                    value={maxPrice}
                    onChange={(e) => setMaxPrice(Number(e.target.value))}
                    className="mt-3 w-full accent-espresso"
                  />
                  <div className="flex justify-between text-[11px] text-muted">
                    <span>$25</span>
                    <span>$200</span>
                  </div>
                </div>
              </div>

              {/* Bottom Actions */}
              <div className="flex items-center gap-3 border-t border-hairline pt-4">
                <button
                  onClick={clearAllFilters}
                  className="flex-1 rounded-[2px] border border-hairline py-3 text-xs font-medium uppercase tracking-[0.1em] text-ink hover:bg-hairline/40"
                >
                  Reset
                </button>
                <button
                  onClick={() => setMobileFiltersOpen(false)}
                  className="flex-1 rounded-[2px] bg-espresso py-3 text-xs font-medium uppercase tracking-[0.1em] text-ivory hover:bg-ink"
                >
                  View ({filteredProducts.length})
                </button>
              </div>
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
