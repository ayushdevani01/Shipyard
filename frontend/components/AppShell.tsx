"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { ChevronDown, Folder, Home, LogOut, UserRound } from "lucide-react";
import { useAuth } from "@/components/AuthProvider";
import { BrandMark } from "@/components/BrandMark";
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem,
  DropdownMenuLabel, DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

interface AppShellProps {
  children: React.ReactNode;
  title?: string;
  actions?: React.ReactNode;
  workspace?: boolean;
}

export function AppShell({ children, title, actions, workspace }: AppShellProps) {
  const { disconnect, token, demoMode } = useAuth();
  const router = useRouter();
  useEffect(() => {
    if (!title) return;
    const previousTitle = document.title;
    document.title = `${title} · Shipyard`;
    return () => { document.title = previousTitle; };
  }, [title]);

  return (
    <div className={`app-shell${workspace ? " app-shell-workspace" : ""}`}>
      <a href="#workspace-content" className="shell-skip">Skip to content</a>
      <header className="shell-bar">
        <nav aria-label="Breadcrumb" className="shell-crumbs">
          <Link href="/dashboard" className="shell-brand" aria-label="Shipyard projects">
            <BrandMark size={26} />
            <span>Shipyard</span>
          </Link>
          {title && <>
            <span aria-hidden="true" className="shell-divider">/</span>
            <span className="shell-location" aria-current="page" title={title}>{title}</span>
          </>}
        </nav>
        <div className="shell-controls">
          {actions}
          {token && (
            <DropdownMenu>
              <DropdownMenuTrigger className="shell-account" aria-label="Account menu">
                <UserRound size={15} /><ChevronDown size={11} />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="shell-account-menu">
                <DropdownMenuGroup>
                  <DropdownMenuLabel>{demoMode ? "Local playground" : "GitHub account"}</DropdownMenuLabel>
                  <DropdownMenuItem onClick={() => router.push("/dashboard")}><Folder /> Projects</DropdownMenuItem>
                  <DropdownMenuItem onClick={() => router.push("/")}><Home /> Shipyard home</DropdownMenuItem>
                  {!demoMode && <DropdownMenuItem onClick={() => { disconnect(); router.replace("/"); }}>
                    <LogOut /> Sign out
                  </DropdownMenuItem>}
                </DropdownMenuGroup>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
      </header>
      <main tabIndex={-1} id="workspace-content" className="app-main">{children}</main>
    </div>
  );
}
