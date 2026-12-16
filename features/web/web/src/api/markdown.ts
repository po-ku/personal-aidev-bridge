import { apiRequest } from "./client";

export type MarkdownFileEntry = { path: string; size: number; mod_time: string };
export type MarkdownFileList = { files: MarkdownFileEntry[]; truncated: boolean };
export type MarkdownDocument = { path: string; content: string; size: number; mod_time: string };

// listMarkdownFiles returns the .md files of a registered workspace, newest first.
export async function listMarkdownFiles(workDir: string): Promise<MarkdownFileList> {
  return apiRequest<MarkdownFileList>(`/api/web/markdown/files?work_dir=${encodeURIComponent(workDir)}`);
}

// getMarkdown returns one workspace-relative .md file.
export async function getMarkdown(workDir: string, path: string): Promise<MarkdownDocument> {
  return apiRequest<MarkdownDocument>(
    `/api/web/markdown?work_dir=${encodeURIComponent(workDir)}&path=${encodeURIComponent(path)}`,
  );
}
