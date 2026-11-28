// Aster & Thread — shared product catalog.
// All page agents consume this single source of truth.

export type Category = 'men' | 'women' | 'boys' | 'girls'

export type Badge = 'New' | 'Sale' | 'Bestseller'

export interface Product {
  id: string
  name: string
  category: Category
  price: number
  /** Original price when on sale (rendered strikethrough). */
  compareAtPrice?: number
  badge?: Badge
  colors: string[]
  /** Primary image (served from /public). */
  image: string
  /** Extra gallery views (PDP). Falls back to [image]. */
  gallery?: string[]
  sizes: string[]
  description: string
}

export const INSTAGRAM_URL = 'https://instagram.com/aster.and.thread'
export const INSTAGRAM_HANDLE = '@aster.and.thread'
export const WHATSAPP_URL = 'https://wa.me/15551201428'

export const products: Product[] = [
  {
    id: 'camden-wool-coat',
    name: 'Camden Wool Coat',
    category: 'women',
    price: 148,
    badge: 'New',
    colors: ['Camel', 'Ivory', 'Charcoal'],
    image: `${import.meta.env.BASE_URL}p-camel-coat.jpg`,
    gallery: [`${import.meta.env.BASE_URL}p-camel-coat.jpg`, `${import.meta.env.BASE_URL}p-camel-coat-2.jpg`, `${import.meta.env.BASE_URL}p-camel-coat-3.jpg`, `${import.meta.env.BASE_URL}p-camel-coat-4.jpg`],
    sizes: ['XS', 'S', 'M', 'L'],
    description:
      'A double-faced camel wool overcoat with horn buttons and a relaxed, borrow-from-the-boys cut. Warm without weight.',
  },
  {
    id: 'sand-linen-shirt',
    name: 'Sand Linen Shirt',
    category: 'men',
    price: 58,
    badge: 'New',
    colors: ['Sand', 'Ivory', 'Olive'],
    image: `${import.meta.env.BASE_URL}p-linen-shirt.jpg`,
    sizes: ['S', 'M', 'L', 'XL'],
    description:
      'Breathable European flax in a relaxed camp-collar fit. Softens beautifully with every wash.',
  },
  {
    id: 'cream-rib-knit',
    name: 'Cream Rib Knit',
    category: 'women',
    price: 64,
    badge: 'Bestseller',
    colors: ['Cream', 'Camel', 'Espresso'],
    image: `${import.meta.env.BASE_URL}p-rib-knit.jpg`,
    sizes: ['XS', 'S', 'M', 'L'],
    description:
      'A chunky ribbed crew in a soft wool blend. The sweater our regulars buy in two colors.',
  },
  {
    id: 'pleated-trouser',
    name: 'Pleated Trouser',
    category: 'men',
    price: 78,
    colors: ['Charcoal', 'Espresso'],
    image: `${import.meta.env.BASE_URL}p-charcoal-trouser.jpg`,
    sizes: ['30', '32', '34', '36'],
    description:
      'Double-pleated with a tapered leg and a cropped hem. Tailored, but easy enough for Sunday.',
  },
  {
    id: 'espresso-slip-dress',
    name: 'Espresso Slip Dress',
    category: 'women',
    price: 84,
    colors: ['Espresso', 'Ink'],
    image: `${import.meta.env.BASE_URL}p-midi-dress.jpg`,
    sizes: ['XS', 'S', 'M', 'L'],
    description:
      'A bias-cut midi in washed satin. Wears alone in summer, over a knit when it turns.',
  },
  {
    id: 'olive-utility-overshirt',
    name: 'Olive Utility Overshirt',
    category: 'men',
    price: 72,
    badge: 'New',
    colors: ['Olive', 'Camel'],
    image: `${import.meta.env.BASE_URL}p-overshirt.jpg`,
    sizes: ['S', 'M', 'L', 'XL'],
    description:
      'A sturdy cotton-twill overshirt with patch pockets. The third layer that goes with everything.',
  },
  {
    id: 'mid-wash-denim-jacket',
    name: 'Mid-Wash Denim Jacket',
    category: 'boys',
    price: 46,
    compareAtPrice: 58,
    badge: 'Sale',
    colors: ['Mid-wash'],
    image: `${import.meta.env.BASE_URL}p-boys-denim.jpg`,
    sizes: ['4Y', '6Y', '8Y', '10Y'],
    description:
      'Soft-washed denim with room to grow. Survives the playground, photographs well.',
  },
  {
    id: 'cream-chino',
    name: 'Cream Chino',
    category: 'boys',
    price: 34,
    colors: ['Cream', 'Olive'],
    image: `${import.meta.env.BASE_URL}p-boys-chino.jpg`,
    sizes: ['4Y', '6Y', '8Y', '10Y'],
    description:
      'A soft brushed-cotton chino with an adjustable waist. Dressy enough for dinner, tough enough for after.',
  },
  {
    id: 'rose-cord-pinafore',
    name: 'Rose Cord Pinafore',
    category: 'girls',
    price: 42,
    colors: ['Dusty rose'],
    image: `${import.meta.env.BASE_URL}p-girls-pinafore.jpg`,
    sizes: ['3Y', '4Y', '6Y', '8Y'],
    description:
      'Fine-wale corduroy in dusty rose, layered over anything cream. Wooden buttons, deep pockets.',
  },
  {
    id: 'pointelle-cardigan',
    name: 'Pointelle Cardigan',
    category: 'girls',
    price: 38,
    colors: ['Cream', 'Dusty rose'],
    image: `${import.meta.env.BASE_URL}p-girls-cardigan.jpg`,
    sizes: ['3Y', '4Y', '6Y', '8Y'],
    description:
      'A delicate pointelle knit with shell buttons. Light enough for spring, sweet all year.',
  },
  {
    id: 'everyday-trench',
    name: 'Everyday Trench',
    category: 'women',
    price: 132,
    badge: 'Bestseller',
    colors: ['Beige', 'Olive'],
    image: `${import.meta.env.BASE_URL}p-trench.jpg`,
    sizes: ['XS', 'S', 'M', 'L'],
    description:
      'A water-resistant beige trench cut for movement. The coat you reach for nine months a year.',
  },
  {
    id: 'heavyweight-tee',
    name: 'Heavyweight Ivory Tee',
    category: 'men',
    price: 28,
    colors: ['Ivory', 'Ink', 'Olive'],
    image: `${import.meta.env.BASE_URL}p-tee.jpg`,
    sizes: ['S', 'M', 'L', 'XL'],
    description:
      '220gsm organic cotton with a collar that keeps its shape. The only white tee rule: buy two.',
  },
]

export const newArrivalIds = [
  'camden-wool-coat',
  'sand-linen-shirt',
  'espresso-slip-dress',
  'olive-utility-overshirt',
  'rose-cord-pinafore',
  'mid-wash-denim-jacket',
]

export const bestsellerIds = [
  'cream-rib-knit',
  'pleated-trouser',
  'pointelle-cardigan',
  'everyday-trench',
]

export const newArrivals = newArrivalIds
  .map((id) => products.find((p) => p.id === id))
  .filter((p): p is Product => Boolean(p))

export const bestsellers = bestsellerIds
  .map((id) => products.find((p) => p.id === id))
  .filter((p): p is Product => Boolean(p))

export function getProduct(id: string | undefined): Product | undefined {
  return products.find((p) => p.id === id)
}

export const categoryLabels: Record<Category, string> = {
  men: 'Men',
  women: 'Women',
  boys: 'Boys',
  girls: 'Girls',
}

export const categoryCounts: Record<Category, number> = {
  men: 24,
  women: 31,
  boys: 14,
  girls: 16,
}
