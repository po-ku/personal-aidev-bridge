import { apiRequest } from "./client";

export type AgentInfo = {
  name: string;
  supports_interrupt_resume?: boolean;
};

// listAgents returns registered coding-agent names from CAWA GET /api/v1/agents.
export async function listAgents(): Promise<string[]> {
  const data = await apiRequest<AgentInfo[]>("/api/v1/agents");
  return data.map((a) => a.name?.trim() ?? "").filter((n) => n.length > 0);
}
