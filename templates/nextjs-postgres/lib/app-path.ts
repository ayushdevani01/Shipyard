/** Prefix client-side API/asset requests in embedded preview; empty on deployment. */
export function appPath(path: string): string {
  if (!path.startsWith('/') || path.startsWith('//')) {
    throw new Error('appPath expects an app-relative path beginning with /');
  }
  return `${process.env.NEXT_PUBLIC_SHIPYARD_BASE_PATH || ''}${path}`;
}
