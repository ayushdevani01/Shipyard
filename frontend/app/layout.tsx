import type { Metadata, Viewport } from "next";
import { GeistSans } from "geist/font/sans";
import { GeistMono } from "geist/font/mono";
import { AuthProvider } from "@/components/AuthProvider";
import { TooltipProvider } from "@/components/ui/tooltip";
import "./globals.css";
import "./workspace.css";
import "./brand.css";

export const metadata: Metadata = {
  title: { default: "Shipyard — Build and ship software", template: "%s · Shipyard" },
  description: "Build with an AI coding agent, edit your source, test a running preview, and publish your project to GitHub in one workspace.",
  icons: {
    icon: [
      { url: "/favicon.ico", sizes: "16x16 32x32 48x48" },
      { url: "/brand/favicon.svg", type: "image/svg+xml", sizes: "any" },
    ],
    apple: "/brand/apple-touch-icon.png",
  },
};

export const viewport: Viewport = { themeColor: "#141517", colorScheme: "dark" };

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" className={`dark font-sans ${GeistSans.variable} ${GeistMono.variable}`}>
      <body>
        <TooltipProvider><AuthProvider>{children}</AuthProvider></TooltipProvider>
      </body>
    </html>
  );
}
