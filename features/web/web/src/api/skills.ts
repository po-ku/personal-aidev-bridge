import { apiRequest } from "./client";

export type SkillInfo = {
  name: string;
  description: string;
};

// listSkills returns workspace-local Cursor skills under .cursor/skills.
export async function listSkills(workDir: string): Promise<SkillInfo[]> {
  return apiRequest<SkillInfo[]>(`/api/web/skills?work_dir=${encodeURIComponent(workDir)}`);
}
