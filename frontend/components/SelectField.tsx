"use client";

import type { RefObject } from "react";
import { Select } from "@base-ui/react/select";
import { Check, ChevronDown } from "lucide-react";
import "./select-field.css";

type Props = {
  id: string;
  label: string;
  value: string;
  options: { value: string; label: string }[];
  placeholder: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  required?: boolean;
  portalContainer?: RefObject<HTMLElement | null>;
};

export function SelectField({ id, label, value, options, placeholder, onChange, disabled, required, portalContainer }: Props) {
  return (
    <Select.Root<string> id={id} value={value || null} items={options} disabled={disabled} required={required} onValueChange={(next) => onChange(next ?? "")}>
      <Select.Trigger className="sy-input sy-select-trigger" aria-label={label}>
        <Select.Value placeholder={placeholder} />
        <Select.Icon><ChevronDown size={14} strokeWidth={1.75} aria-hidden /></Select.Icon>
      </Select.Trigger>
      <Select.Portal container={portalContainer}>
        <Select.Positioner className="sy-select-positioner" side="bottom" align="start" sideOffset={5}
          alignItemWithTrigger={false} collisionAvoidance={{ side: "none", align: "shift" }}>
          <Select.Popup className="sy-select-popup">
            <Select.List className="sy-select-list">
              {options.map((option) => (
                <Select.Item key={option.value} value={option.value} className="sy-select-item">
                  <Select.ItemText>{option.label}</Select.ItemText>
                  <Select.ItemIndicator><Check size={14} strokeWidth={1.75} aria-hidden /></Select.ItemIndicator>
                </Select.Item>
              ))}
            </Select.List>
          </Select.Popup>
        </Select.Positioner>
      </Select.Portal>
    </Select.Root>
  );
}
