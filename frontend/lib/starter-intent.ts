export const STARTER_INTENT_KEY = "shipyard.create.starter.v1";

export function starterIntent(value: string | null) {
  if (!value) return null;
  const builtin = ["nextjs-postgres", "react-vite", "react-landing", "react-portfolio", "react-dashboard", "react-lume-studio", "react-clothing"];
  return builtin.includes(value) || /^(?:react-cento|react-animated|web-animated)-[a-z0-9]+(?:-[a-z0-9]+)*$/.test(value) ? value : null;
}
