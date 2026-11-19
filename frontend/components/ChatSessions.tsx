"use client";

import { Check, ChevronDown, MessageSquare, Plus } from "lucide-react";
import type { Session } from "@/lib/types";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

export function chatLabel(chat: Session, chats: Session[]): string {
  if (chat.id.startsWith("project-")) return "Main chat";
  const others = chats
    .filter((item) => !item.id.startsWith("project-"))
    .sort(
      (a, b) =>
        (a.createdAt ?? "").localeCompare(b.createdAt ?? "") ||
        a.id.localeCompare(b.id),
    );
  return `Chat ${others.findIndex((item) => item.id === chat.id) + 2}`;
}

export function ChatSessions({
  chats,
  selected,
  disabled,
  onSelect,
  onCreate,
}: {
  chats: Session[];
  selected: string;
  disabled?: boolean;
  onSelect: (id: string) => void;
  onCreate: () => void;
}) {
  const current = chats.find((chat) => chat.id === selected);
  return (
    <div className="studio-sessions">
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="ghost"
              size="sm"
              disabled={disabled}
              aria-label="Switch project chat"
              className="studio-session-switch"
            />
          }
        >
          <MessageSquare className="size-3.5" />
          <span className="truncate">
            {current ? chatLabel(current, chats) : "Chats"}
          </span>
          <ChevronDown className="size-3" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="max-h-72 overflow-y-auto">
          {chats.map((chat) => (
            <DropdownMenuItem
              key={chat.id}
              onClick={() => onSelect(chat.id)}
              aria-current={chat.id === selected ? "true" : undefined}
            >
              <span className="flex-1">{chatLabel(chat, chats)}</span>
              {chat.id === selected ? <Check className="size-3.5 text-muted-foreground" aria-label="Current chat" /> : null}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <Button
        variant="ghost"
        size="icon-sm"
        disabled={disabled}
        aria-label="New project chat"
        title="New chat (shares the project files)"
        onClick={onCreate}
      >
        <Plus />
      </Button>
    </div>
  );
}
