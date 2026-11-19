"use client";

import { useEffect, useRef, useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowUpRight, CornerDownLeft, Database, Menu, X } from "lucide-react";
import { useAuth } from "@/components/AuthProvider";
import { armEntrance } from "@/lib/entrance";
import { Wordmark } from "@/components/BrandMark";
import { HeroPrompt } from "@/components/landing/HeroPrompt";
import { LaunchSequence } from "@/components/landing/LaunchSequence";
import { FigureAgent, FigureCheckpoints, FigureModels, FigurePicker, FigureRepository } from "@/components/landing/Figures";

const NAV = [
  { href: "#how", label: "How it works" },
  { href: "#inside", label: "Features" },
  { href: "#starters", label: "Starters" },
];

const STARTERS = [
  { id: "react-portfolio", title: "Portfolio", image: "portfolio", body: "An editorial index for case studies and contact.", alt: "Studio Vale portfolio starter: a serif headline and a list of case studies" },
  { id: "react-dashboard", title: "Dashboard", image: "dashboard", body: "A filterable operations dashboard with sample data.", alt: "Freightline dashboard starter: order counts and a table filtered by status" },
  { id: "react-landing", title: "SaaS landing page", image: "landing", body: "A product-led homepage with an interactive demo.", alt: "Freightline landing page starter with a dispatch board demo" },
  { id: "react-vite", title: "Blank React", image: "blank", body: "A minimal canvas when you know exactly what you want.", alt: "Blank React starter showing a single heading" },
] as const;

function Nav({ signedIn, ready }: { signedIn: boolean; ready: boolean }) {
  const [open, setOpen] = useState(false);
  const [scrolled, setScrolled] = useState(false);
  const toggle = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 8);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        toggle.current?.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  return (
    <header className="lp-nav" data-scrolled={scrolled} data-open={open}>
      <div className="lp-wrap lp-nav-inner">
        <Link href="/" className="lp-nav-home" aria-label="Shipyard home">
          <Wordmark size={22} />
        </Link>
        <nav className="lp-nav-links" aria-label="Main">
          {NAV.map((item) => <a key={item.href} href={item.href}>{item.label}</a>)}
        </nav>
        <div className="lp-nav-actions" data-ready={ready}>
          {signedIn ? (
            <Link className="sy-btn sy-btn--primary sy-btn--sm" href="/dashboard" onNavigate={armEntrance}>Open dashboard</Link>
          ) : (
            <>
              <Link className="sy-btn sy-btn--ghost sy-btn--sm lp-nav-login" href="/login">Log in</Link>
              <Link className="sy-btn sy-btn--primary sy-btn--sm" href="/login?mode=signup">Sign up</Link>
            </>
          )}
          <button
            ref={toggle}
            type="button"
            className="sy-btn sy-btn--ghost sy-btn--sm sy-btn--icon lp-nav-toggle"
            aria-expanded={open}
            aria-controls="lp-mobile-nav"
            aria-label={open ? "Close menu" : "Open menu"}
            onClick={() => setOpen(!open)}
          >
            {open ? <X /> : <Menu />}
          </button>
        </div>
      </div>
      {open && (
        <nav id="lp-mobile-nav" className="lp-mobile-nav" aria-label="Main">
          {NAV.map((item) => <a key={item.href} href={item.href} onClick={() => setOpen(false)}>{item.label}</a>)}
          {!signedIn && <Link href="/login" onClick={() => setOpen(false)}>Log in</Link>}
        </nav>
      )}
    </header>
  );
}

function Cell({ title, children, className }: { title: string; children: React.ReactNode; className?: string }) {
  return (
    <div className={["lp-cell", className].filter(Boolean).join(" ")}>
      <h3>{title}</h3>
      <p>{children}</p>
    </div>
  );
}

function Inside() {
  return (
    <section id="inside" className="lp-section lp-inside" aria-labelledby="lp-inside-title">
      <div className="lp-wrap">
        <header className="lp-head">
          <h2 id="lp-inside-title">One workspace. <span>From the first prompt to published code.</span></h2>
        </header>
      </div>
      <div className="lp-grid">
        <div className="lp-wrap lp-grid-inner">
          <div className="lp-art lp-span-2" data-fig="01"><FigureAgent /></div>
          <Cell title="A coding agent that shows its work">
            OpenCode runs inside your project. Its plan, the files it reads, its edits and their diffs appear in the conversation as they happen, and you can stop a turn at any point.
          </Cell>

          <Cell title="Point at what you mean" className="lp-cell-left">
            Turn on the picker and click anything in the live preview. The element’s file, line and tag travel with your next message, up to ten at a time.
          </Cell>
          <div className="lp-art lp-span-2 lp-art-tall" data-fig="02"><FigurePicker /></div>

          <div className="lp-trio">
            <div className="lp-trio-item">
              <div className="lp-art lp-art-small" data-fig="03"><FigureCheckpoints /></div>
              <Cell title="Edit, run, restore">
                Open any file and save with <kbd className="sy-kbd">⌘</kbd> <kbd className="sy-kbd">S</kbd>. Run build and test, keep checkpoints you can restore, and download a ZIP whenever you like.
              </Cell>
            </div>
            <div className="lp-trio-item">
              <div className="lp-art lp-art-small" data-fig="04"><FigureRepository /></div>
              <Cell title="Scoped to the repository you choose">
                Import a GitHub repository or publish to one you pick. Each import and publish runs with a token limited to that one repository.
              </Cell>
            </div>
            <div className="lp-trio-item">
              <div className="lp-art lp-art-small" data-fig="05"><FigureModels /></div>
              <Cell title="Free models, or your own key">
                Projects start on OpenCode’s free models. Add an OpenAI, Anthropic or Gemini key in settings when you want a different model.
              </Cell>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}

function Starters({ href }: { href: string }) {
  return (
    <section id="starters" className="lp-section lp-starters" aria-labelledby="lp-starters-title">
      <div className="lp-wrap">
        <header className="lp-head lp-head-split">
          <h2 id="lp-starters-title">Start from something that runs. <span>Every starter is real source code.</span></h2>
        </header>
        <ul className="lp-starter-list">
          {STARTERS.map((starter) => (
            <li key={starter.id}>
              <Link href={`${href}?starter=${starter.id}`} className="lp-starter" aria-label={`Start a project from the ${starter.title} starter`}>
                <span className="lp-starter-shot">
                  <span className="lp-starter-chrome" aria-hidden><i /><i /><i /></span>
                  <Image src={`/starters/${starter.image}.jpg`} alt={starter.alt} width={900} height={520} sizes="(max-width: 700px) 92vw, (max-width: 1100px) 46vw, 300px" />
                </span>
                <span className="lp-starter-meta">
                  <b>{starter.title}</b>
                  <span>React, Vite</span>
                </span>
                <span className="lp-starter-body">{starter.body}</span>
                <ArrowUpRight className="lp-starter-go" aria-hidden />
              </Link>
            </li>
          ))}
        </ul>
        <Link href={`${href}?starter=nextjs-postgres`} className="lp-starter-row">
          <Database aria-hidden />
          <span><b>Need a database?</b> Start from Next.js + Postgres: Drizzle ORM and a dedicated Postgres database for the project.</span>
          <ArrowUpRight aria-hidden />
        </Link>
      </div>
    </section>
  );
}

/** The closing call to action: a keycap you can click, or just press Return. */
function Launch({ href, signedIn }: { href: string; signedIn: boolean }) {
  const router = useRouter();
  const section = useRef<HTMLElement>(null);
  const [pressed, setPressed] = useState(false);

  useEffect(() => {
    const el = section.current;
    if (!el) return;
    let visible = false;
    const observer = new IntersectionObserver(([entry]) => { visible = entry.isIntersecting && entry.intersectionRatio > 0.45; }, { threshold: [0, 0.45, 0.8] });
    observer.observe(el);
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      const typing = target && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT|BUTTON|A)$/.test(target.tagName));
      if (!visible || typing || event.key !== "Enter" || event.metaKey || event.ctrlKey || event.altKey) return;
      event.preventDefault();
      setPressed(true);
      if (signedIn) armEntrance();
      setTimeout(() => router.push(href), 220);
    };
    window.addEventListener("keydown", onKey);
    return () => {
      observer.disconnect();
      window.removeEventListener("keydown", onKey);
    };
  }, [href, router, signedIn]);

  return (
    <section ref={section} className="lp-section lp-launch" aria-labelledby="lp-launch-title">
      <div className="lp-wrap lp-launch-inner">
        <h2 id="lp-launch-title">Describe your first app. <span>It opens with its own files, chat and preview.</span></h2>
        <Link
          href={href}
          onNavigate={signedIn ? armEntrance : undefined}
          className="lp-key"
          data-pressed={pressed}
          onPointerDown={() => setPressed(true)}
          onPointerUp={() => setPressed(false)}
          onPointerLeave={() => setPressed(false)}
        >
          <span className="lp-key-cap">
            <span className="lp-key-label">{signedIn ? "Open dashboard" : "Start building"}</span>
            <CornerDownLeft aria-hidden />
          </span>
        </Link>
        <p className="lp-launch-note">Press <kbd className="sy-kbd">Return</kbd> {signedIn ? "to open your dashboard" : "to sign in with GitHub"}</p>
      </div>
    </section>
  );
}

export function Landing() {
  const { token, ready } = useAuth();
  const signedIn = Boolean(token);
  const href = signedIn ? "/dashboard" : "/login";

  return (
    <div className="lp" id="top">
      <a className="lp-skip" href="#lp-main">Skip to content</a>
      <Nav signedIn={signedIn} ready={ready} />
      <main id="lp-main">
        <section className="lp-hero" aria-labelledby="lp-title">
          <div className="lp-hero-grid" aria-hidden />
          <div className="lp-wrap lp-hero-inner">
            <h1 id="lp-title">
              <span className="lp-hero-line">Describe it. Watch it build.</span>
              <span className="lp-hero-line lp-hero-muted">Ship the code.</span>
            </h1>
            <p className="lp-hero-lede">
              Shipyard turns a prompt into a running project. An AI agent writes the code, a live preview shows each change, and the source goes to your GitHub.
            </p>
            <HeroPrompt signedIn={signedIn} />
            <p className="lp-hero-note">Sign in with GitHub to start. You choose which repositories Shipyard can see.</p>
          </div>
        </section>

        <section id="how" className="lp-section lp-how" aria-labelledby="lp-how-title">
          <div className="lp-wrap">
            <header className="lp-head">
              <h2 id="lp-how-title">From sentence to source. <span>Scroll through one project, start to finish.</span></h2>
            </header>
          </div>
          <div className="lp-wrap lp-how-body">
            <LaunchSequence />
          </div>
        </section>

        <Inside />
        <Starters href={href} />
        <Launch href={href} signedIn={signedIn} />
      </main>
      <footer className="lp-footer">
        <div className="lp-wrap lp-footer-inner">
          <Link href="/" aria-label="Shipyard home"><Wordmark size={18} tone="mono" /></Link>
          <nav aria-label="Footer">
            {NAV.map((item) => <a key={item.href} href={item.href}>{item.label}</a>)}
            <Link href={signedIn ? "/dashboard" : "/login"} onNavigate={signedIn ? armEntrance : undefined}>{signedIn ? "Dashboard" : "Log in"}</Link>
          </nav>
          <span className="lp-footer-note">© 2026 Shipyard</span>
        </div>
      </footer>
    </div>
  );
}
