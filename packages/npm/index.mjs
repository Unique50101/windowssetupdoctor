import { execFile } from 'node:child_process';
import { realpathSync, statSync } from 'node:fs';
import { delimiter, isAbsolute, relative, resolve, dirname } from 'node:path';
import { promisify } from 'node:util';
import { fileURLToPath } from 'node:url';

const execute = promisify(execFile);
const maxOutput = 4 * 1024 * 1024;
const version = 1;

export function parseReport(output) {
  if (typeof output !== 'string' || Buffer.byteLength(output) > maxOutput) {
    throw new TypeError('Expected a Windows Setup Doctor report under 4 MiB.');
  }
  let input;
  try { input = JSON.parse(output.replace(/^\uFEFF/, '')); }
  catch { throw new TypeError('The report is not valid JSON.'); }
  if (input?.schemaVersion !== version || typeof input.platform !== 'string' ||
      typeof input.workspace !== 'string' || !Array.isArray(input.findings) ||
      !input.findings.every((item) => item && ['code', 'severity', 'title', 'detail', 'fix'].every((key) =>
        typeof item[key] === 'string'))) {
    throw new TypeError('Not a supported Windows Setup Doctor report (schema 1).');
  }
  return input;
}

function inside(root, candidate) {
  const rel = relative(root, candidate);
  return rel === '' || (!isAbsolute(rel) && !/^\.\.(?:[\\/]|$)/.test(rel));
}

function isFile(file) {
  try { return statSync(file).isFile(); } catch { return false; }
}

function canonical(file) {
  try { return realpathSync(file); } catch { return file; }
}

export function resolveExecutable(executable, { workspace = process.cwd() } = {}) {
  if (executable === undefined) {
    if (process.platform !== 'win32' || !['x64', 'arm64'].includes(process.arch)) {
      throw new Error('The native scanner requires Windows x64 or Arm64. Saved JSON reports can be read on any platform.');
    }
    const bundled = fileURLToPath(new URL(`./native/win-${process.arch}/windowssetupdoctor.exe`, import.meta.url));
    if (isFile(bundled)) return bundled;
    const selected = canonical(resolve(workspace));
    const cwd = canonical(process.cwd());
    for (const entry of (process.env.PATH || '').split(delimiter).slice(0, 128)) {
      if (!/^[a-z]:[\\/]/i.test(entry)) continue;
      const candidate = resolve(entry, 'windowssetupdoctor.exe');
      const actual = canonical(candidate);
      if (!/^[a-z]:[\\/]/i.test(actual) || inside(selected, candidate) || inside(selected, actual) ||
          inside(cwd, candidate) || inside(cwd, actual)) continue;
      if (isFile(actual)) return actual;
    }
    throw new Error('The scanner executable was not found. Install the Windows CLI or supply --exe with its absolute path.');
  }
  if (typeof executable !== 'string' || !isAbsolute(executable) || executable.includes('\u0000')) {
    throw new TypeError('Pass an absolute path to a trusted scanner executable.');
  }
  if (process.platform === 'win32' && !/\.exe$/i.test(executable)) {
    throw new TypeError('Pass the native .exe, not a shell script or command wrapper.');
  }
  if (!isFile(executable)) {
    throw new Error('The scanner executable was not found. Install the Windows CLI or supply --exe with its absolute path.');
  }
  return executable;
}

export function scanArguments({ workspace = process.cwd(), editorPython, redact = false } = {}) {
  if (typeof workspace !== 'string' || workspace.length === 0 || workspace.includes('\u0000')) {
    throw new TypeError('Expected a workspace path.');
  }
  const args = ['scan', '--workspace', resolve(workspace), '--format', 'json'];
  if (editorPython !== undefined) {
    if (typeof editorPython !== 'string' || !isAbsolute(editorPython) || editorPython.includes('\u0000')) {
      throw new TypeError('Expected an absolute editor Python path.');
    }
    args.push('--editor-python', editorPython);
  }
  if (redact) args.push('--redact');
  return args;
}

export async function scan({ executable, workspace, editorPython, redact, timeoutMs = 30000 } = {}) {
  if (!Number.isSafeInteger(timeoutMs) || timeoutMs < 1 || timeoutMs > 120000) {
    throw new RangeError('Timeout must be 1 to 120000 milliseconds.');
  }
  const args = scanArguments({ workspace, editorPython, redact });
  const file = resolveExecutable(executable, { workspace: args[2] });
  let stdout;
  try {
    ({ stdout } = await execute(file, args, {
      cwd: dirname(file), shell: false, timeout: timeoutMs, maxBuffer: maxOutput, windowsHide: true
    }));
  } catch (error) {
    const status = Number.isInteger(error?.code) ? ` (exit ${error.code})` : '';
    throw new Error(`Native scan did not complete${status}. Run the trusted scanner directly for details.`);
  }
  return parseReport(stdout);
}
