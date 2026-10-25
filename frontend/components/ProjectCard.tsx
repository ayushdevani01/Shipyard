"use client";

import Link from "next/link";
import type { Project } from "@/lib/types";

interface ProjectCardProps {
  project: Project;
}

export function ProjectCard({ project }: ProjectCardProps) {
  return (
    <Link href={`/projects/${project.id}`} className="project-card">
      <div className="project-card-head">
        <h3>{project.name}</h3>
        <span className="badge">{project.template}</span>
      </div>
      <p className="project-slug">{project.slug}</p>
      <div className="project-meta">
        {project.previewUrl && (
          <span className="meta-chip preview">Preview ready</span>
        )}
        {project.deployUrl && (
          <span className="meta-chip deploy">Deployed</span>
        )}
      </div>
    </Link>
  );
}
