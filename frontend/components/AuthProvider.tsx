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
import { getApiBase, request } from "@/lib/api";
import type { AvatarPreference, Profile } from "@/lib/profile";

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
  login: string;
  profile: Profile | null;
  saveAvatar: (avatar: AvatarPreference) => Promise<void>;
  disconnect: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [token, setTokenState] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const [demoMode, setDemoMode] = useState(false);
  const [login, setLogin] = useState("");
  const [profile, setProfile] = useState<Profile | null>(null);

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
          setLogin(user?.login ?? "");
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

  useEffect(() => {
    if (!token) return;
    const controller = new AbortController();
    void request<Profile>("/v1/settings/profile", { signal: controller.signal, cache: "no-store" })
      .then((loaded) => {
        if (!controller.signal.aborted) setProfile((current) => current ?? loaded);
      })
      .catch(() => { /* The account remains usable when profile loading fails. */ });
    return () => controller.abort();
  }, [token]);

  const saveAvatar = useCallback(async (avatar: AvatarPreference) => {
    const saved = await request<Profile>("/v1/settings/profile", {
      method: "PUT",
      body: JSON.stringify({ avatar }),
    });
    setProfile(saved);
  }, []);

  const disconnect = useCallback(() => {
    clearLegacyBrowserAuth();
    setTokenState(null);
    setDemoMode(false);
    setLogin("");
    setProfile(null);
    void fetch(`${getApiBase()}/auth/logout`, {
      method: "POST",
      credentials: "include",
    }).catch(() => {});
  }, []);

  const value = useMemo(
    () => ({ token, ready, demoMode, login, profile, saveAvatar, disconnect }),
    [token, ready, demoMode, login, profile, saveAvatar, disconnect],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used within AuthProvider");
  return ctx;
}
