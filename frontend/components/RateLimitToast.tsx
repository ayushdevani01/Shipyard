"use client";

import { useCallback, useEffect, useState } from "react";
import { RateLimitError } from "@/lib/types";

interface RateLimitToastProps {
  error: RateLimitError | null;
  onDismiss: () => void;
}

export function RateLimitToast({ error, onDismiss }: RateLimitToastProps) {
  const [countdown, setCountdown] = useState<number | null>(null);

  useEffect(() => {
    if (!error) {
      setCountdown(null);
      return;
    }
    const initial = error.retryAfter ?? 30;
    setCountdown(initial);
    const interval = setInterval(() => {
      setCountdown((c) => {
        if (c === null || c <= 1) {
          clearInterval(interval);
          return 0;
        }
        return c - 1;
      });
    }, 1000);
    return () => clearInterval(interval);
  }, [error]);

  if (!error) return null;

  return (
    <div className="rate-limit-toast" role="alert">
      <div className="rate-limit-content">
        <strong>429 — Rate limited</strong>
        <p>{error.message}</p>
        {countdown !== null && countdown > 0 && (
          <p className="rate-limit-countdown">Retry in {countdown}s</p>
        )}
      </div>
      <button type="button" className="btn-ghost btn-sm" onClick={onDismiss}>
        Dismiss
      </button>
    </div>
  );
}

export function useRateLimitHandler() {
  const [rateLimitError, setRateLimitError] = useState<RateLimitError | null>(
    null,
  );

  const handleError = useCallback((err: unknown): boolean => {
    if (err instanceof RateLimitError) {
      setRateLimitError(err);
      return true;
    }
    return false;
  }, []);

  const dismissRateLimit = useCallback(() => setRateLimitError(null), []);

  return {
    rateLimitError,
    dismissRateLimit,
    handleError,
  };
}
