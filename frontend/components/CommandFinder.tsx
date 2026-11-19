"use client";

import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { CornerDownLeft, Search } from "lucide-react";
import "./dialog.css";

export interface FinderItem {
  id: string;
  group: "Projects" | "Actions" | "Go to";
  label: string;
  hint?: string;
  icon: ReactNode;
  run: () => void;
}

/** A small ⌘K finder: type to filter projects and actions, arrows to move, Enter to open. */
export function CommandFinder({ open, onClose, items }: { open: boolean; onClose: () => void; items: FinderItem[] }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);

  const results = useMemo(() => {
    const q = query.trim().toLowerCase();
    const matched = q
      ? items.filter((item) => `${item.label} ${item.hint ?? ""}`.toLowerCase().includes(q))
      : items;
    const order = ["Projects", "Actions", "Go to"];
    return [...matched].sort((a, b) => order.indexOf(a.group) - order.indexOf(b.group));
  }, [items, query]);

  useEffect(() => {
    const element = dialog.current;
    if (!element) return;
    if (open && !element.open) {
      setQuery("");
      setActive(0);
      element.showModal();
      requestAnimationFrame(() => input.current?.focus());
    } else if (!open && element.open) {
      element.close();
    }
  }, [open]);

  useEffect(() => setActive(0), [query]);

  useEffect(() => {
    document.getElementById(`finder-option-${active}`)?.scrollIntoView({ block: "nearest" });
  }, [active]);

  function choose(index: number) {
    const item = results[index];
    if (!item) return;
    onClose();
    item.run();
  }

  let lastGroup = "";
  return (
    <dialog
      ref={dialog}
      className="dlg shell-finder"
      aria-label="Find projects and actions"
      onCancel={(event) => { event.preventDefault(); onClose(); }}
      onClick={(event) => { if (event.target === event.currentTarget) onClose(); }}
    >
      <div className="shell-finder-search">
        <Search size={15} strokeWidth={1.75} aria-hidden />
        <input
          ref={input}
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Find a project or action…"
          role="combobox"
          aria-expanded="true"
          aria-controls="finder-list"
          aria-activedescendant={results.length ? `finder-option-${active}` : undefined}
          onKeyDown={(event) => {
            if (event.key === "ArrowDown") { event.preventDefault(); setActive((i) => Math.min(results.length - 1, i + 1)); }
            else if (event.key === "ArrowUp") { event.preventDefault(); setActive((i) => Math.max(0, i - 1)); }
            else if (event.key === "Enter") { event.preventDefault(); choose(active); }
          }}
        />
        <kbd className="sy-kbd">Esc</kbd>
      </div>
      <ul id="finder-list" role="listbox" aria-label="Results" className="shell-finder-list">
        {results.length === 0 && <li className="shell-finder-empty">Nothing matches “{query}”.</li>}
        {results.map((item, index) => {
          const header = item.group !== lastGroup ? item.group : null;
          lastGroup = item.group;
          return (
            <li key={item.id} role="presentation">
              {header && <div className="shell-finder-group" role="presentation">{header}</div>}
              <div
                id={`finder-option-${index}`}
                role="option"
                aria-selected={index === active}
                className="shell-finder-option"
                onMouseMove={() => setActive(index)}
                onClick={() => choose(index)}
              >
                <span className="shell-finder-icon">{item.icon}</span>
                <span className="shell-finder-label">{item.label}</span>
                {item.hint && <span className="shell-finder-hint">{item.hint}</span>}
                {index === active && <CornerDownLeft size={13} strokeWidth={1.75} className="shell-finder-enter" aria-hidden />}
              </div>
            </li>
          );
        })}
      </ul>
    </dialog>
  );
}
