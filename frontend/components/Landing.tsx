"use client";

import { useEffect, useRef, useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { ArrowDown, ArrowRight, ArrowUp, ArrowUpRight, Check, FileCode2, Folder, GitBranch, GitCommitHorizontal, Menu, MessageSquare, Monitor, X } from "lucide-react";
import { useAuth } from "@/components/AuthProvider";
import { BrandMark } from "@/components/BrandMark";

const chapters = [
  { title: "Describe the idea", detail: "Start with a brief. Your coding agent works in the project, where you can follow each change and open the files behind it." },
  { title: "Work on the preview", detail: "Run the app beside the conversation. Try an interaction, select an element to refine, or edit the source yourself." },
  { title: "Publish the source", detail: "Choose a GitHub repository and publish your saved files when you’re ready. The project stays yours to develop and deploy." },
] as const;

const starters = [
  { id: "react-portfolio", title: "Portfolio", image: "portfolio", alt: "Studio Vale’s editorial portfolio with a case study index" },
  { id: "react-dashboard", title: "Dashboard", image: "dashboard", alt: "Freightline’s dispatch dashboard with orders grouped by status" },
  { id: "react-landing", title: "SaaS landing page", image: "landing", alt: "Freightline’s landing page with an interactive dispatch board" },
] as const;

function Wordmark() {
  return <span className="landing-wordmark"><BrandMark size={29} /><span>Shipyard</span></span>;
}

function StoryIllustration({ chapter }: { chapter: number }) {
  if (chapter === 1) {
    return (
      <div className="landing-example-window">
        <div className="landing-window-bar"><Monitor size={15} /> Preview <span>studio-vale</span></div>
        <div className="landing-portfolio">
          <span className="landing-portfolio-name">Studio Vale</span>
          <strong>Design for places<br />people share.</strong>
          <details><summary>Reading room <span>+</span></summary><p>An identity and publishing system for a neighborhood library.</p></details>
          <details><summary>Field notes <span>+</span></summary><p>A quieter interface for collecting observations on the move.</p></details>
        </div>
      </div>
    );
  }
  if (chapter === 2) {
    return (
      <div className="landing-example-window">
        <div className="landing-window-bar"><GitBranch size={15} /> GitHub <span>Publish source</span></div>
        <div className="landing-publish">
          <div className="landing-repo-name"><Folder size={22} /> studio-vale</div>
          <p>Saved project files</p>
          <div className="landing-file"><FileCode2 /> src/App.jsx <Check /></div>
          <div className="landing-file"><FileCode2 /> src/styles.css <Check /></div>
          <div className="landing-publish-target"><GitCommitHorizontal size={21} /><span>Publish to a selected repository</span></div>
        </div>
      </div>
    );
  }
  return (
    <div className="landing-example-window">
      <div className="landing-window-bar"><MessageSquare size={15} /> Project conversation <span>studio-vale</span></div>
      <div className="landing-conversation">
        <span className="landing-speaker">You</span>
        <p className="landing-prompt">Build an editorial portfolio for Studio Vale. Give each project a short, expandable case study.</p>
        <div className="landing-agent-name"><BrandMark size={16} /> Shipyard</div>
        <div className="landing-file"><FileCode2 /> src/App.jsx <span>Edited</span></div>
        <div className="landing-file"><FileCode2 /> src/styles.css <span>Edited</span></div>
      </div>
    </div>
  );
}

function Workflow() {
  const [chapter, setChapter] = useState(0);
  return (
    <section id="workflow" className="landing-section" aria-labelledby="landing-workflow-title">
      <div className="landing-section-head">
        <p className="landing-kicker"><span aria-hidden="true" />The workflow</p>
        <h2 id="landing-workflow-title">One project, from end to end.</h2>
      </div>
      <div className="landing-workflow">
        <div className="landing-chapters">
          {chapters.map((item, index) => (
            <div className="landing-chapter" data-current={chapter === index} key={item.title}>
              <h3>
                <button type="button" onClick={() => setChapter(index)} aria-expanded={chapter === index} aria-controls={'landing-chapter-description-' + index}>
                  <span className="landing-step">{String(index + 1).padStart(2, "0")}</span>
                  {item.title}
                  <ArrowUpRight size={16} aria-hidden="true" />
                </button>
              </h3>
              <p id={'landing-chapter-description-' + index} hidden={chapter !== index}>{item.detail}</p>
            </div>
          ))}
        </div>
        <div className="landing-story-stage" role="group" aria-label={chapters[chapter].title + " example"}>
          <div className="landing-stage-caption"><span>Workflow example</span><span>{String(chapter + 1).padStart(2, "0")} / 03</span></div>
          <div className="landing-stage-contents" key={chapter}><StoryIllustration chapter={chapter} /></div>
        </div>
      </div>
    </section>
  );
}

export function Landing() {
  const { token } = useAuth();
  const workspaceHref = token ? "/dashboard" : "/login";
  const [menuOpen, setMenuOpen] = useState(false);
  const menuButton = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!menuOpen) return;
    function dismiss(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setMenuOpen(false);
        menuButton.current?.focus();
      }
    }
    window.addEventListener("keydown", dismiss);
    return () => window.removeEventListener("keydown", dismiss);
  }, [menuOpen]);

  return (
    <div className="landing-page" id="top">
      <a className="landing-skip" href="#landing-main">Skip to content</a>
      <header className="landing-header">
        <div className="landing-wrap landing-header-inner">
          <Link className="landing-home" href="/" aria-label="Shipyard home"><Wordmark /></Link>
          <nav className="landing-desktop-nav" aria-label="Main navigation">
            <a href="#workflow">Workflow</a>
            <a href="#starters">Starters</a>
          </nav>
          <div className="landing-header-actions">
            <Link className="landing-header-access" href={workspaceHref}>{token ? "Dashboard" : "Log in"} <ArrowUpRight size={14} aria-hidden="true" /></Link>
            <button className="landing-menu-toggle" ref={menuButton} type="button" aria-label={menuOpen ? "Close navigation" : "Open navigation"} aria-expanded={menuOpen} aria-controls="landing-mobile-navigation" onClick={() => setMenuOpen(!menuOpen)}>{menuOpen ? <X size={20} /> : <Menu size={20} />}</button>
          </div>
        </div>
        {menuOpen && <nav id="landing-mobile-navigation" className="landing-mobile-nav" aria-label="Mobile navigation">
          <a href="#workflow" onClick={() => setMenuOpen(false)}>Workflow <ArrowDown size={15} /></a>
          <a href="#starters" onClick={() => setMenuOpen(false)}>Starters <ArrowDown size={15} /></a>
        </nav>}
      </header>

      <main id="landing-main" className="landing-wrap">
        <section className="landing-hero" aria-labelledby="landing-title">
          <div className="landing-intro">
            <div className="landing-hero-title">
              <p className="landing-kicker"><span aria-hidden="true" />AI development workspace</p>
              <h1 id="landing-title">From first prompt<br /><span>to working app.</span></h1>
            </div>
            <div className="landing-hero-aside">
              <p>Build with a coding agent, shape your app in a live preview, and ship the source to GitHub.</p>
              <Link className="landing-primary" href={workspaceHref}>{token ? "Open workspace" : "Start building"} <ArrowRight size={17} aria-hidden="true" /></Link>
            </div>
          </div>
          <div className="landing-harbor">
            <Image src="/brand/shipyard-harbor.webp" alt="An orange shipping container among the structures of an industrial harbor" fill sizes="(max-width: 1440px) 100vw, 1344px" preload />
          </div>
        </section>

        <Workflow />

        <section className="landing-section landing-starters" id="starters" aria-labelledby="landing-starters-title">
          <div className="landing-section-head">
            <p className="landing-kicker"><span aria-hidden="true" />Starter library</p>
            <div className="landing-starter-title"><h2 id="landing-starters-title">A starting point for your idea.</h2><p>Open a starter with working source, then make it yours in the workspace.</p></div>
          </div>
          <div className="landing-starter-grid">
            {starters.map((starter) => (
              <Link
                key={starter.id}
                className="landing-starter-link"
                href={workspaceHref + "?starter=" + starter.id}
                aria-label={"Start a project with the " + starter.title + " starter"}
              >
                <figure>
                  <div className={'landing-starter-image landing-starter-' + starter.image}>
                    <Image src={'/starters/' + starter.image + '.jpg'} alt={starter.alt} width={600} height={338} sizes="(max-width: 620px) 90vw, 32vw" />
                  </div>
                  <figcaption>
                    <h3>{starter.title}</h3>
                    <span>React / Vite</span>
                    <ArrowUpRight size={16} aria-hidden="true" />
                  </figcaption>
                </figure>
              </Link>
            ))}
          </div>
        </section>
        <section className="landing-final" aria-labelledby="landing-final-title">
          <div><p className="landing-kicker"><span aria-hidden="true" />Your workspace</p><h2 id="landing-final-title">What will you build?</h2></div>
          <Link className="landing-primary" href={workspaceHref}>{token ? "Open workspace" : "Start building"} <ArrowRight size={17} aria-hidden="true" /></Link>
        </section>
      </main>
      <footer className="landing-footer"><div className="landing-wrap landing-footer-inner">
        <Link href="/" aria-label="Shipyard home"><Wordmark /></Link>
        <a href="#top">Back to top <ArrowUp size={14} aria-hidden="true" /></a>
      </div></footer>
    </div>
  );
}

