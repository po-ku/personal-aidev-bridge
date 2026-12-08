import { FormEvent, useState } from "react";
import { SandboxMode } from "../api/sessions";

export type NewSessionFormProps = {
  disabled: boolean;
  onCreate: (sandboxMode: SandboxMode) => void;
};

export function NewSessionForm({ disabled, onCreate }: NewSessionFormProps) {
  const [sandboxMode, setSandboxMode] = useState<SandboxMode>("workspace-write");

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    onCreate(sandboxMode);
  }

  return (
    <form onSubmit={handleSubmit}>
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
