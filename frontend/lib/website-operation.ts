// Keep an uncertain POST stable across modal remounts and page reloads. This is
// an operation identifier, never an authentication credential.
export type WebsiteOperation = { operationId: string; repositoryId: number; retry: string };
const key = (project: string) => `shipyard:website-operation:${project}`;
export function pendingWebsiteOperation(project: string): WebsiteOperation | undefined {
  try { const value = JSON.parse(sessionStorage.getItem(key(project)) || "null");
    if (value && typeof value.operationId === "string" && Number.isSafeInteger(value.repositoryId) && typeof value.retry === "string") return value;
  } catch { /* Storage is optional. */ }
}
export function beginWebsiteOperation(project: string, repositoryId: number, retry = ""): WebsiteOperation {
  const previous = pendingWebsiteOperation(project);
  if (previous?.repositoryId === repositoryId && previous.retry === retry) return previous;
  const next = { operationId: crypto.randomUUID(), repositoryId, retry };
  try { sessionStorage.setItem(key(project), JSON.stringify(next)); } catch { /* Keep the current request's ID. */ }
  return next;
}
export function clearWebsiteOperation(project: string, operationId: string) {
  if (pendingWebsiteOperation(project)?.operationId !== operationId) return;
  try { sessionStorage.removeItem(key(project)); } catch { /* Storage is optional. */ }
}
