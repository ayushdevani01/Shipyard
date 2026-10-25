"use client";

import Link from "next/link";
import { useAuth } from "@/components/AuthProvider";
import { useRouter } from "next/navigation";
import { Box, ChevronRight, LogOut } from "lucide-react";
import { Button } from "@/components/ui/button";

interface AppShellProps {
  children: React.ReactNode;
  title?: string;
  actions?: React.ReactNode;
  workspace?: boolean;
}

export function AppShell({ children, title, actions, workspace }: AppShellProps) {
  const { disconnect, token, demoMode } = useAuth();
  const router = useRouter();

  const handleLogout = () => {
    disconnect();
    router.push("/");
  };

  return (
    <div className={`app-shell${workspace ? " app-shell-workspace" : ""}`}>
      <header className="topbar">
        <div className="topbar-left">
          <Link href="/dashboard" className="brand">
            <span className="brand-mark"><Box className="size-4" strokeWidth={1.5} /></span>
            <span>Shipyard</span>
          </Link>
          {title && <><ChevronRight className="size-3 text-muted-foreground" /><span className="topbar-title">{title}</span></>}
        </div>
        <div className="topbar-right">
          {actions}
          {token && (
            <span className="token-badge" title={demoMode ? "Local testing: sign-in bypassed" : "Signed in with GitHub"}>
              ● {demoMode ? "Local playground" : "GitHub"}
            </span>
          )}
          {!demoMode && <Button
            type="button"
            variant="ghost" size="xs"
            onClick={handleLogout}
          >
            <LogOut /> Sign out
          </Button>}
        </div>
      </header>
      <main className="app-main">{children}</main>
    </div>
  );
}
