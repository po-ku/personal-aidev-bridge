import { FormEvent, useEffect, useState } from "react";
import { agentDisplayName } from "../agentDisplayName";
import { SandboxMode } from "../api/sessions";

export type NewSessionFormProps = {
  disabled: boolean;
  agents: string[];
  onCreate: (sandboxMode: SandboxMode, agent: string) => void;
};

function defaultAgent(agents: string[]): string {
  if (agents.includes("cursor")) {
    return "cursor";
  }
  return agents[0] ?? "cursor";
}

export function NewSessionForm({ disabled, agents, onCreate }: NewSessionFormProps) {
  const [sandboxMode, setSandboxMode] = useState<SandboxMode>("workspace-write");
  const [agent, setAgent] = useState(() => defaultAgent(agents));

  useEffect(() => {
    setAgent((current) => {
      if (agents.includes(current)) {
        return current;
      }
      return defaultAgent(agents);
    });
  }, [agents]);

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    onCreate(sandboxMode, agent);
  }

  return (
    <form onSubmit={handleSubmit}>
      <label>
        エージェント
        <select
          data-testid="agent-select"
          value={agent}
          disabled={disabled}
          onChange={(e) => setAgent(e.target.value)}
        >
          {agents.map((name) => (
            <option key={name} value={name}>
              {agentDisplayName(name)}
            </option>
          ))}
        </select>
      </label>
      <label>
        権限モード
        <select
          data-testid="sandbox-mode-select"
          value={sandboxMode}
          disabled={disabled}
          onChange={(e) => setSandboxMode(e.target.value as SandboxMode)}
        >
          <option value="read-only">read-only</option>
          <option value="workspace-write">workspace-write</option>
          <option value="danger-full-access">danger-full-access</option>
        </select>
      </label>
      <button type="submit" data-testid="create-session-btn" disabled={disabled}>
        新規セッション
      </button>
    </form>
  );
}
