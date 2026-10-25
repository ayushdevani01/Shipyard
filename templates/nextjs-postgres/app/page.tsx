import { queryNow } from '@/lib/db';

export default async function HomePage() {
  const now = await queryNow();

  return (
    <main className="flex min-h-screen flex-col items-center justify-center gap-6 p-8">
      <div className="max-w-lg text-center">
        <p className="mb-2 text-sm font-medium uppercase tracking-widest text-zinc-400">
          Shipyard template
        </p>
        <h1 className="text-3xl font-semibold tracking-tight">
          Next.js + Postgres
        </h1>
        <p className="mt-3 text-zinc-400">
          Choose Select element in the Shipyard preview, then click what you want
          to edit.
        </p>
      </div>

      <div
        className={`rounded-xl border px-6 py-4 text-sm ${
          now
            ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
            : 'border-amber-500/30 bg-amber-500/10 text-amber-200'
        }`}
      >
        {now ? (
          <>
            <strong className="font-medium">Database connected</strong>
            <p className="mt-1 font-mono text-xs opacity-90">
              SELECT now() → {now.toISOString()}
            </p>
          </>
        ) : (
          <>
            <strong className="font-medium">Database offline</strong>
            <p className="mt-1 opacity-90">
              Set <code className="font-mono text-xs">DATABASE_URL</code> in{' '}
              <code className="font-mono text-xs">.env</code> to connect Postgres.
            </p>
          </>
        )}
      </div>
    </main>
  );
}
