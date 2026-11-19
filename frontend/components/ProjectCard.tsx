"use client";

import Link from "next/link";
import { ArrowUpRight, GitBranch } from "lucide-react";
import { StarterGlyph } from "@/components/StarterArtwork";
import type { Project } from "@/lib/types";

export function projectStatus(project: Project): { label: string; tone: "ok" | "brand" | "idle" } {
  if (project.deployUrl) return { label: "Deployed", tone: "ok" };
  if (project.previewUrl) return { label: "Preview ready", tone: "brand" };
  return { label: "Workspace", tone: "idle" };
}

/** "just now", "12m ago", "3h ago", "4d ago", then a short date. */
export function timeAgo(iso?: string, now = Date.now()): string | null {
  if (!iso) return null;
  const then = Date.parse(iso);
  if (Number.isNaN(then)) return null;
  const minutes = Math.max(0, Math.round((now - then) / 60000));
  if (minutes < 1) return "just now";
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.round(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.round(hours / 24);
  if (days < 7) return `${days}d ago`;
  return new Date(then).toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

/** One project as a dense list row (Linear-style). The whole row opens the studio. */
export function ProjectRow({ project, templateName, showUrl }: { project: Project; templateName?: string; showUrl?: boolean }) {
  const source = project.githubRepo ? [project.githubOwner, project.githubRepo].filter(Boolean).join("/") : project.slug;
  const status = projectStatus(project);
  const created = timeAgo(project.createdAt);
  return (
    <li className="dash-row">
      <Link href={`/projects/${project.id}`} className="dash-row-link">
        <span className="dash-row-glyph"><StarterGlyph id={project.template} size={15} /></span>
        <span className="dash-row-name">{project.name}</span>
        <span className="dash-row-source">
          {project.githubRepo && <GitBranch size={11} strokeWidth={1.75} aria-hidden />}
          {source}
        </span>
        <span className="dash-row-spacer" />
        <span className="dash-row-stack">{templateName || project.template}</span>
        <span className="dash-row-status"><span className="sy-dot" data-tone={status.tone} />{status.label}</span>
        <span className="dash-row-date">{created ? <time dateTime={project.createdAt}>{created}</time> : null}</span>
      </Link>
      {showUrl && project.deployUrl && (
        <a className="dash-row-url" href={project.deployUrl} target="_blank" rel="noreferrer">
          {project.deployUrl.replace(/^https?:\/\//, "")}
          <ArrowUpRight size={12} strokeWidth={1.75} aria-hidden />
          <span className="sr-only">(opens in a new tab)</span>
        </a>
      )}
    </li>
  );
}
