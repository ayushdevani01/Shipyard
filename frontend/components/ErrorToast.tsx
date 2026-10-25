"use client";

import { useCallback, useEffect, useState } from "react";

interface ErrorToastProps {
  message: string | null;
  onDismiss: () => void;
  title?: string;
}

const AUTO_DISMISS_MS = 6000;

export function ErrorToast({
  message,
  onDismiss,
  title = "Error",
}: ErrorToastProps) {
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(onDismiss, AUTO_DISMISS_MS);
    return () => clearTimeout(timer);
  }, [message, onDismiss]);

  if (!message) return null;

  return (
    <div className="error-toast" role="alert">
      <div className="error-toast-content">
        <strong>{title}</strong>
        <p>{message}</p>
      </div>
      <button type="button" className="btn-ghost btn-sm" onClick={onDismiss}>
        Dismiss
      </button>
    </div>
  );
}

export function useErrorToast(): {
  errorMessage: string | null;
  showError: (message: string) => void;
  dismissError: () => void;
} {
  const [errorMessage, setErrorMessage] = useState<string | null>(null);

  const showError = useCallback((message: string) => {
    setErrorMessage(message);
  }, []);

  const dismissError = useCallback(() => {
    setErrorMessage(null);
  }, []);

  return {
    errorMessage,
    showError,
    dismissError,
  };
}
