/** Map registry agent names to human-readable labels for UI selects. */
export function agentDisplayName(name: string): string {
  switch (name) {
    case "claudecode":
      return "Claude Code";
    case "cursor":
      return "Cursor";
    default:
      return name;
  }
}
