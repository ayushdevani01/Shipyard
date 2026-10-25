import { drizzle } from 'drizzle-orm/node-postgres';
import { sql } from 'drizzle-orm';
import { Pool } from 'pg';

let pool: Pool | undefined;

function getPool(): Pool | null {
  const url = process.env.DATABASE_URL;
  if (!url) return null;

  if (!pool) {
    pool = new Pool({ connectionString: url });
  }
  return pool;
}

export const db = (() => {
  const p = getPool();
  return p ? drizzle(p) : null;
})();

/** Returns Postgres server time, or null when DATABASE_URL is missing or unreachable. */
export async function queryNow(): Promise<Date | null> {
  const p = getPool();
  if (!p) return null;

  try {
    const result = await p.query<{ now: Date }>('SELECT now() AS now');
    return result.rows[0]?.now ?? null;
  } catch {
    return null;
  }
}

/** Drizzle SQL helper for typed raw queries elsewhere in the app. */
export { sql };
