import type { Metadata } from 'next';
import { ElementClickBridge } from '@/components/element-click-bridge';
import './globals.css';

export const metadata: Metadata = {
  title: 'Shipyard App',
  description: 'Next.js + Postgres template for Shipyard',
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en">
      <body className="min-h-screen bg-zinc-950 text-zinc-50 antialiased">
        {children}
        {process.env.NODE_ENV === 'development' && <ElementClickBridge />}
      </body>
    </html>
  );
}
