import { apiRequest } from "./client";

export type Workspace = {
  name: string;
  path: string;
};

export async function listWorkspaces(): Promise<Workspace[]> {
  return apiRequest<Workspace[]>("/api/web/workspaces");
}

export async function addWorkspace(name: string, path: string): Promise<Workspace> {
  return apiRequest<Workspace>("/api/web/workspaces", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name, path }),
  });
}

export async function removeWorkspace(name: string): Promise<void> {
  await apiRequest<void>(`/api/web/workspaces/${encodeURIComponent(name)}`, {
    method: "DELETE",
  });
}
