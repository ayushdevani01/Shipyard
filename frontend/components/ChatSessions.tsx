"use client";

import { ChevronDown, MessageSquare, Plus } from "lucide-react";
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
    <div className="flex min-w-0 items-center gap-0.5">
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="ghost"
              size="xs"
              disabled={disabled}
              aria-label="Switch project chat"
              className="max-w-36"
            />
          }
        >
          <MessageSquare className="size-3" />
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
              {chatLabel(chat, chats)}
              {chat.id === selected ? " · Current" : ""}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <Button
        variant="ghost"
        size="icon-xs"
        disabled={disabled}
        aria-label="New project chat"
        title="New chat · shared project files"
        onClick={onCreate}
      >
        <Plus />
      </Button>
    </div>
  );
}
