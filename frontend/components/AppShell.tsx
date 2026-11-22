"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  ChevronDown, CloudUpload, FolderGit2, Home, LayoutGrid, LogOut, Menu, PenSquare, Search, Settings2, UserRound, X,
} from "lucide-react";
import { useAuth } from "@/components/AuthProvider";
import { ProfileAvatar, ProfileSettings } from "@/components/ProfileSettings";
import { BrandMark } from "@/components/BrandMark";
import { StarterGlyph } from "@/components/StarterArtwork";
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem,
  DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { Project } from "@/lib/types";
import { clearEntrance, peekEntrance, prefersReducedMotion } from "@/lib/entrance";
import "./app-shell.css";

export type ShellView = "home" | "projects" | "deployments" | "starters";

export const SHELL_VIEWS: { view: ShellView; label: string; icon: typeof Home }[] = [
  { view: "home", label: "Home", icon: Home },
  { view: "projects", label: "Projects", icon: LayoutGrid },
  { view: "deployments", label: "Deployments", icon: CloudUpload },
  { view: "starters", label: "Starters", icon: FolderGit2 },
];

/** Long enough for the last part of the entrance to settle. */
const ENTRANCE_MS = 2000;

/** Dashboard wiring for the sidebar. Without it, nav items link to /dashboard views. */
export interface ShellSidebar {
  view: ShellView;
  onNavigate: (view: ShellView) => void;
  projects: Project[];
  deploymentCount: number;
  onNewProject: () => void;
  onImport: () => void;
  onSettings: () => void;
  onFind: () => void;
}

interface AppShellProps {
  children: ReactNode;
  title?: string;
  /** Shown left of the title in the content header (dashboard mode). */
  titleIcon?: ReactNode;
  actions?: ReactNode;
  workspace?: boolean;
  sidebar?: ShellSidebar;
}

const isMac = () => typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

function AccountMenu({ variant }: { variant: "workspace" | "bar" }) {
  const { disconnect, token, demoMode, login, profile } = useAuth();
  const router = useRouter();
  const [profileOpen, setProfileOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  if (!token) return null;
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          ref={trigger}
          className={variant === "workspace" ? "shell-ws-trigger" : "shell-account"}
          aria-label={variant === "workspace" ? "Workspace menu" : "Account menu"}
        >
          {variant === "workspace" ? (
            <>
              <BrandMark size={18} tone="brand" />
              <span className="shell-ws-name">Shipyard</span>
              <ChevronDown size={13} strokeWidth={1.75} className="shell-ws-caret" />
            </>
          ) : (
            <ProfileAvatar avatar={profile?.avatar} size={26} />
          )}
        </DropdownMenuTrigger>
        <DropdownMenuContent align={variant === "workspace" ? "start" : "end"} className="shell-menu">
          <DropdownMenuGroup>
            <DropdownMenuLabel>{login || (demoMode ? "Local playground" : "GitHub account")}</DropdownMenuLabel>
            <DropdownMenuItem onClick={() => setProfileOpen(true)}><UserRound /> Profile settings</DropdownMenuItem>
            <DropdownMenuItem onClick={() => router.push("/dashboard?view=projects")}><LayoutGrid /> Projects</DropdownMenuItem>
            <DropdownMenuItem onClick={() => router.push("/")}><BrandMark size={16} /> Shipyard home</DropdownMenuItem>
          </DropdownMenuGroup>
          {!demoMode && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem onClick={() => { disconnect(); router.replace("/"); }}>
                <LogOut /> Sign out
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      {profileOpen && <ProfileSettings onClose={() => {
        setProfileOpen(false);
        requestAnimationFrame(() => trigger.current?.focus());
      }} />}
    </>
  );
}

function Sidebar({ sidebar, onNavigated }: { sidebar?: ShellSidebar; onNavigated: () => void }) {
  const [recentOpen, setRecentOpen] = useState(true);
  const [mac, setMac] = useState(false);
  useEffect(() => setMac(isMac()), []);
  const projects = sidebar?.projects ?? [];
  const recent = [...projects]
    .sort((a, b) => (b.createdAt ?? "").localeCompare(a.createdAt ?? ""))
    .slice(0, 5);
  const counts: Partial<Record<ShellView, number>> = sidebar
    ? { projects: projects.length, deployments: sidebar.deploymentCount || undefined }
    : {};

  const navItem = ({ view, label, icon: Icon }: (typeof SHELL_VIEWS)[number]) => {
    const current = sidebar?.view === view;
    const inner = (
      <>
        <Icon size={16} strokeWidth={1.75} aria-hidden />
        <span>{label}</span>
        {counts[view] ? <span className="shell-count">{counts[view]}</span> : null}
      </>
    );
    return sidebar ? (
      <button
        key={view}
        type="button"
        className="shell-nav-item"
        aria-current={current ? "page" : undefined}
        onClick={() => { sidebar.onNavigate(view); onNavigated(); }}
      >
        {inner}
      </button>
    ) : (
      <Link key={view} className="shell-nav-item" href={view === "home" ? "/dashboard" : `/dashboard?view=${view}`}>{inner}</Link>
    );
  };

  return (
    <>
      <div className="shell-side-head">
        <AccountMenu variant="workspace" />
        <div className="shell-side-tools">
          {sidebar && (
            <button type="button" className="shell-icon-btn" onClick={() => { sidebar.onFind(); onNavigated(); }} aria-label="Find projects and actions" title={`Find  ${mac ? "⌘" : "Ctrl "}K`}>
              <Search size={15} strokeWidth={1.75} />
            </button>
          )}
          {sidebar && (
            <button type="button" className="shell-icon-btn shell-icon-btn-raised" onClick={() => { sidebar.onNewProject(); onNavigated(); }} aria-label="New project" title="New project">
              <PenSquare size={15} strokeWidth={1.75} />
            </button>
          )}
        </div>
      </div>

      <nav className="shell-nav" aria-label="Workspace">
        {SHELL_VIEWS.map(navItem)}
      </nav>

      {recent.length > 0 && (
        <section className="shell-recent" aria-label="Recent projects">
          <button type="button" className="shell-group-toggle" aria-expanded={recentOpen} onClick={() => setRecentOpen(!recentOpen)}>
            Recent <ChevronDown size={12} strokeWidth={2} aria-hidden />
          </button>
          {recentOpen && (
            <ul>
              {recent.map((project) => (
                <li key={project.id}>
                  <Link className="shell-nav-item shell-recent-item" href={`/projects/${project.id}`} onClick={onNavigated}>
                    <StarterGlyph id={project.template} size={15} />
                    <span>{project.name}</span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

      {sidebar && (
        <div className="shell-side-foot">
          <button type="button" className="shell-nav-item" onClick={() => { sidebar.onImport(); onNavigated(); }}>
            <FolderGit2 size={16} strokeWidth={1.75} aria-hidden /><span>Import from GitHub</span>
          </button>
          <button type="button" className="shell-nav-item" onClick={() => { sidebar.onSettings(); onNavigated(); }}>
            <Settings2 size={16} strokeWidth={1.75} aria-hidden /><span>Model keys</span>
          </button>
        </div>
      )}
    </>
  );
}

export function AppShell({ children, title, titleIcon, actions, workspace, sidebar }: AppShellProps) {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const drawer = useRef<HTMLElement>(null);
  const menuButton = useRef<HTMLButtonElement>(null);
  // Right after signing in, the workspace assembles itself once: the sidebar
  // slides in, then the header, then the content. The dashboard only mounts
  // the shell in the browser, so reading sessionStorage here is safe.
  const [entrance, setEntrance] = useState(
    () => !workspace && typeof window !== "undefined" && peekEntrance() && !prefersReducedMotion(),
  );

  useEffect(() => {
    if (!entrance) return;
    clearEntrance();
    const done = window.setTimeout(() => setEntrance(false), ENTRANCE_MS);
    return () => window.clearTimeout(done);
  }, [entrance]);

  useEffect(() => {
    if (!title) return;
    const previousTitle = document.title;
    document.title = `${title} · Shipyard`;
    return () => { document.title = previousTitle; };
  }, [title]);

  useEffect(() => {
    if (!drawerOpen) return;
    drawer.current?.querySelector<HTMLElement>("button, a")?.focus();
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") { setDrawerOpen(false); menuButton.current?.focus(); }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [drawerOpen]);

  if (workspace) {
    return (
      <div className="app-shell app-shell-workspace">
        <a href="#workspace-content" className="shell-skip">Skip to content</a>
        <header className="shell-topbar">
          <nav aria-label="Breadcrumb" className="shell-crumbs">
            <Link href="/dashboard" className="shell-crumb-mark" aria-label="Shipyard projects">
              <BrandMark size={18} tone="brand" />
            </Link>
            <Link href="/dashboard?view=projects" className="shell-crumb-link">Projects</Link>
            {title && (
              <>
                <span aria-hidden="true" className="shell-crumb-sep">/</span>
                <span className="shell-crumb-current" aria-current="page" title={title}>{title}</span>
              </>
            )}
          </nav>
          <div className="shell-topbar-actions">
            {actions}
            <AccountMenu variant="bar" />
          </div>
        </header>
        <main tabIndex={-1} id="workspace-content" className="app-main">{children}</main>
      </div>
    );
  }

  return (
    <div className="app-shell shell-frame" data-drawer={drawerOpen || undefined} data-entrance={entrance || undefined}>
      <a href="#workspace-content" className="shell-skip">Skip to content</a>
      <header className="shell-mobilebar">
        <button ref={menuButton} type="button" className="shell-icon-btn" aria-label="Open navigation" aria-expanded={drawerOpen} aria-controls="shell-sidebar" onClick={() => setDrawerOpen(true)}>
          <Menu size={17} strokeWidth={1.75} />
        </button>
        <Link href="/dashboard" className="shell-mobile-brand" aria-label="Shipyard home view">
          <BrandMark size={18} tone="brand" /><span>{title ?? "Shipyard"}</span>
        </Link>
        <div className="shell-mobile-actions">
          {sidebar && (
            <button type="button" className="shell-icon-btn shell-icon-btn-raised" aria-label="New project" onClick={sidebar.onNewProject}>
              <PenSquare size={15} strokeWidth={1.75} />
            </button>
          )}
          <AccountMenu variant="bar" />
        </div>
      </header>
      <button type="button" className="shell-scrim" aria-hidden="true" tabIndex={-1} onClick={() => setDrawerOpen(false)} />
      <aside id="shell-sidebar" ref={drawer} className="shell-sidebar" aria-label="Shipyard navigation">
        <button type="button" className="shell-icon-btn shell-drawer-close" aria-label="Close navigation" onClick={() => { setDrawerOpen(false); menuButton.current?.focus(); }}>
          <X size={16} strokeWidth={1.75} />
        </button>
        <Sidebar sidebar={sidebar} onNavigated={() => setDrawerOpen(false)} />
      </aside>
      <main tabIndex={-1} id="workspace-content" className="app-main shell-main">
        <div className="shell-panel">
          {(title || actions) && (
            <header className="shell-panel-head">
              <h1 className="shell-panel-title">{titleIcon}{title}</h1>
              <div className="shell-panel-actions">
                {actions}
                <div className="shell-desktop-account"><AccountMenu variant="bar" /></div>
              </div>
            </header>
          )}
          <div className="shell-panel-body">{children}</div>
        </div>
      </main>
    </div>
  );
}
