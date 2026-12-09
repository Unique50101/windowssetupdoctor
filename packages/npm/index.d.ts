export interface Finding {
  code: string;
  severity: string;
  title: string;
  detail: string;
  fix: string;
}
export interface Report {
  schemaVersion: 1;
  platform: string;
  workspace: string;
  findings: Finding[];
  tools?: unknown;
}
export interface ScanOptions {
  executable?: string;
  workspace?: string;
  editorPython?: string;
  redact?: boolean;
  timeoutMs?: number;
}
export function parseReport(output: string): Report;
export function resolveExecutable(executable?: string, options?: {workspace?: string}): string;
export function scanArguments(options?: Pick<ScanOptions, 'workspace'|'editorPython'|'redact'>): string[];
export function scan(options?: ScanOptions): Promise<Report>;
