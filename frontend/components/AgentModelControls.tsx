"use client";

import { useState } from "react";
import { ChevronDown } from "lucide-react";
import type { AgentOptions } from "@/lib/types";
import { InputGroupButton } from "@/components/ui/input-group";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

type Props = {
  options?: AgentOptions;
  selectedModel?: AgentOptions["models"][number];
  effectiveVariant?: string | null;
  agent: string;
  busy: boolean;
  onModelChange: (value: string) => void;
  onVariantChange: (value: string) => void;
  onAgentChange: (value: string) => void;
  onConnectModel?: () => void;
};

export function AgentModelControls({
  options,
  selectedModel,
  effectiveVariant,
  agent,
  busy,
  onModelChange,
  onVariantChange,
  onAgentChange,
  onConnectModel,
}: Props) {
  const [modelSearch, setModelSearch] = useState("");
  const variants = selectedModel?.variants ?? [];
  return (
    <>
      {" "}
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <InputGroupButton
              variant="ghost"
              size="sm"
              disabled={busy}
              className="max-w-36 text-[10px]"
            />
          }
        >
          <span className="truncate">
            {selectedModel?.name || (options?.freeOnly ? "Choose a model" : "Default model")}
          </span>
          <ChevronDown className="size-3" />
        </DropdownMenuTrigger>
        <DropdownMenuContent side="top" className="w-72">
          <input
            className="mb-1 h-8 w-full rounded border bg-transparent px-2 text-xs"
            aria-label="Search models"
            placeholder="Search models…"
            value={modelSearch}
            onChange={(event) => setModelSearch(event.target.value)}
            onKeyDown={(event) => event.stopPropagation()}
          />
          {(!options?.freeOnly || options.defaultModel) && <DropdownMenuItem
            onClick={() => {
              onModelChange("");
              onVariantChange("");
            }}
          >
            {options?.freeOnly ? "Recommended free model" : "OpenCode default"}
          </DropdownMenuItem>}
          {onConnectModel && <DropdownMenuItem onClick={onConnectModel}>Connect a model</DropdownMenuItem>}
          {(options?.models ?? [])
            .filter((item) =>
              `${item.name} ${item.provider}`
                .toLowerCase()
                .includes(modelSearch.toLowerCase()),
            )
            .map((item) => (
              <DropdownMenuItem
                key={item.id}
                onClick={() => {
                  onModelChange(item.id);
                  onVariantChange("");
                }}
              >
                <span className="flex flex-col">
                  <span>{item.name}</span>
                  <span className="text-[10px] text-muted-foreground">
                    {item.provider === "google" ? "Google Gemini" : item.provider ?? item.id}
                    {item.free === false && options?.freeOnly ? " · Your API key" : ""}
                  </span>
                </span>
              </DropdownMenuItem>
            ))}
        </DropdownMenuContent>
      </DropdownMenu>
      {variants.length > 0 && (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <InputGroupButton
                variant="ghost"
                size="sm"
                disabled={busy}
                className="text-[10px]"
              />
            }
          >
            <span>{effectiveVariant || "Effort"}</span>
            <ChevronDown className="size-3" />
          </DropdownMenuTrigger>
          <DropdownMenuContent side="top">
            <DropdownMenuItem onClick={() => onVariantChange("")}>
              Default effort
            </DropdownMenuItem>
            {variants.map((item) => (
              <DropdownMenuItem
                key={item}
                onClick={() => onVariantChange(item)}
              >
                {item}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {(options?.agents?.length ?? 0) > 0 && (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <InputGroupButton
                variant="ghost"
                size="sm"
                disabled={busy}
                className="text-[10px]"
              />
            }
          >
            <span>{agent || options?.defaultAgent || "Build"}</span>
            <ChevronDown className="size-3" />
          </DropdownMenuTrigger>
          <DropdownMenuContent side="top">
            <DropdownMenuItem onClick={() => onAgentChange("")}>
              Default agent
            </DropdownMenuItem>
            {options?.agents.map((item) => (
              <DropdownMenuItem
                key={item.name}
                onClick={() => onAgentChange(item.name)}
                title={item.description}
              >
                {item.name}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </>
  );
}
