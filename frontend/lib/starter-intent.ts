export const STARTER_INTENT_KEY = "shipyard.create.starter.v1";

export function starterIntent(value: string | null) {
  return value && ["nextjs-postgres", "react-vite", "react-landing", "react-portfolio", "react-dashboard"].includes(value) ? value : null;
}
