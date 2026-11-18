"use client";

import Link from "next/link";
import { ArrowUpRight, Box, GitBranch, Layers2 } from "lucide-react";
import type { Project } from "@/lib/types";

export function ProjectCard({ project, templateName }: { project: Project; templateName?: string }) {
  const source = project.githubRepo ? [project.githubOwner, project.githubRepo].filter(Boolean).join("/") : project.slug;
  const status = project.deployUrl ? "Deployed" : project.previewUrl ? "Preview ready" : "Workspace";
  return (
    <Link href={`/projects/${project.id}`} className="dock-project">
      <span className="dock-project-icon"><Box size={20} strokeWidth={1.5} /></span>
      <span className="dock-project-heading">
        <strong>{project.name}</strong>
        <small>{project.githubRepo && <GitBranch size={11} />}{source}</small>
      </span>
      <span className="dock-project-stack"><Layers2 size={13} />{templateName || project.template}</span>
      <span className="dock-project-state" data-live={!!project.deployUrl}><i />{status}</span>
      <ArrowUpRight className="dock-project-open" size={16} />
    </Link>
  );
}
