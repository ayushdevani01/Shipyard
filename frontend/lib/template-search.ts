import type { Template } from "./types";

export function matchesTemplate(template: Template, query: string, category = "") {
  const text = [template.name, template.category, template.description, ...(template.stack ?? [])].join(" ").toLowerCase();
  return (!category || template.category === category) && text.includes(query.trim().toLowerCase());
}
