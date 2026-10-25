"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { getApiBase } from "@/lib/api";

// One-way cleanup from the retired browser-token login. Authentication itself
// is owned by the API's HttpOnly GitHub session cookie.
function clearLegacyBrowserAuth() {
  try {
    for (const key of ["shipyard_access_token", "shipyard_pkce_verifier", "shipyard_pkce_state"]) sessionStorage.removeItem(key);
  } catch { /* Storage may be blocked; cookie authentication still works. */ }
  try { localStorage.removeItem("shipyard_token"); } catch { /* Optional migration. */ }
}

interface AuthContextValue {
  token: string | null;
  ready: boolean;
  demoMode: boolean;
  disconnect: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [token, setTokenState] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const [demoMode, setDemoMode] = useState(false);

  useEffect(() => {
    let active = true;
    clearLegacyBrowserAuth();
    fetch(`${getApiBase()}/auth/me`, {
      credentials: "include",
      cache: "no-store",
    })
      .then(async (response) => {
        const user = response.ok ? await response.json() : null;
        if (active) {
          setTokenState(user ? "session" : null);
          setDemoMode(user?.devMode === true);
        }
      })
      .catch(() => {
        if (active) setTokenState(null);
      })
      .finally(() => {
        if (active) setReady(true);
      });
    return () => {
      active = false;
    };
  }, []);

  const disconnect = useCallback(() => {
    clearLegacyBrowserAuth();
    setTokenState(null);
    setDemoMode(false);
    void fetch(`${getApiBase()}/auth/logout`, {
      method: "POST",
      credentials: "include",
    }).catch(() => {});
  }, []);

  const value = useMemo(
    () => ({ token, ready, demoMode, disconnect }),
    [token, ready, demoMode, disconnect],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used within AuthProvider");
  return ctx;
}
