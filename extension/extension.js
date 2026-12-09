'use strict';

const fs = require('node:fs');
const path = require('node:path');
const {execFile} = require('node:child_process');
const {parseReport, reportHtml, plainText, safeText} = require('./report');

const ENGINE_NAME = 'windowssetupdoctor.exe';

function engineArgs(folder, interpreter) {
  const args = ['scan', '--workspace', folder, '--format', 'json', '--source', 'vscode-extension-host'];
  if (interpreter) args.push('--editor-python', interpreter);
  return args;
}

function scanNative(executable, args, signal) {
  return new Promise((resolve, reject) => {
    execFile(executable, args, {
      cwd: path.dirname(executable),
      shell: false,
      windowsHide: true,
      encoding: 'utf8',
      timeout: 25_000,
      maxBuffer: 2 * 1024 * 1024,
      signal
    }, (err, stdout) => err ? reject(err) : resolve(stdout));
  });
}

function isLocalWindowsPath(input) {
  // Accept drive-qualified and extended-length local drive paths only. Relative and network paths cannot select an interpreter.
  return typeof input === 'string' && input.length <= 32_767 && !input.includes('\0') &&
    /^(?:\\\\\?\\)?[A-Za-z]:[\\/]/.test(input);
}

async function selectedPython(vscode, folder) {
  try {
    const python = vscode.extensions.getExtension('ms-python.python');
    if (python?.isActive) {
      const getter = python.exports?.environments?.getActiveEnvironmentPath;
      const target = typeof getter === 'function' ? await getter.call(python.exports.environments, folder.uri) : null;
      if (isLocalWindowsPath(target?.path)) {
        return {path: target.path, source: 'Microsoft Python extension (selected interpreter)'};
      }
    }
  } catch {
    // A missing or incompatible optional extension must not block the scan.
  }
  return {path: null, source: 'Not confirmed. No editor interpreter was passed to the scanner.'};
}

async function chooseWorkspace(vscode) {
  const folders = (vscode.workspace.workspaceFolders || []).filter(f => f.uri.scheme === 'file' && isLocalWindowsPath(f.uri.fsPath));
  if (!folders.length) {
    await vscode.window.showInformationMessage('Open a folder on a local Windows drive before running Windows Setup Doctor.');
    return;
  }
  if (folders.length === 1) return folders[0];
  const activeUri = vscode.window.activeTextEditor?.document?.uri;
  const active = activeUri && vscode.workspace.getWorkspaceFolder(activeUri);
  if (active && active.uri.scheme === 'file' && isLocalWindowsPath(active.uri.fsPath)) return active;
  const selected = await vscode.window.showQuickPick(folders.map(folder => ({
    label: folder.name,
    description: folder.uri.fsPath,
    folder
  })), {placeHolder: 'Choose the project folder to scan'});
  return selected?.folder;
}

function setup(vscode, context, options = {}) {
  const platform = options.platform ?? process.platform;
  const exists = options.exists ?? fs.existsSync;
  const run = options.run ?? scanNative;
  const output = vscode.window.createOutputChannel('Windows Setup Doctor');
  context.subscriptions.push(output);

  let panel;
  context.subscriptions.push({dispose() { panel?.dispose(); }});
  let activeScan = false;

  const showOutput = () => output.show(true);
  async function scan() {
    if (platform !== 'win32' || vscode.env.remoteName) {
      return vscode.window.showInformationMessage('Windows Setup Doctor scans local Windows folders only. WSL, SSH, containers, and other remote workspaces are not supported.');
    }
    if (!vscode.workspace.isTrusted) {
      return vscode.window.showWarningMessage('Windows Setup Doctor cannot scan in Restricted Mode. Only trust a folder if you know its contents.');
    }
    if (activeScan) return vscode.window.showInformationMessage('A Windows Setup Doctor scan is already running.');
    activeScan = true;
    try {
      const folder = await chooseWorkspace(vscode);
      if (!folder) return;
      const executable = context.asAbsolutePath(path.join('bin', ENGINE_NAME));
      if (!exists(executable)) {
        return vscode.window.showErrorMessage('The bundled scanner is missing. Reinstall the Windows build of Windows Setup Doctor.');
      }
      const data = await vscode.window.withProgress({
        location: vscode.ProgressLocation.Notification,
        title: 'Windows Setup Doctor: scanning ' + safeText(folder.name, 100),
        cancellable: true
      }, async (_progress, token) => {
        const abort = new AbortController();
        const onCancel = token.onCancellationRequested(() => abort.abort());
        try {
          if (token.isCancellationRequested) return;
          const interpreter = await selectedPython(vscode, folder);
          if (abort.signal.aborted) return;
          const raw = await run(executable, engineArgs(folder.uri.fsPath, interpreter.path), abort.signal);
          if (abort.signal.aborted) return;
          return {
            report: parseReport(raw),
            scope: {folder: folder.uri.fsPath, pythonSource: interpreter.source}
          };
        } catch (err) {
          if (abort.signal.aborted || err?.name === 'AbortError') return;
          throw err;
        } finally {
          onCancel.dispose();
        }
      });
      if (!data) return;
      output.clear();
      output.appendLine(plainText(data.report, data.scope));
      if (!panel) {
        panel = vscode.window.createWebviewPanel('windowsSetupDoctor.report', 'Windows Setup Doctor', vscode.ViewColumn.Active, {
          enableScripts: false,
          enableCommandUris: false,
          localResourceRoots: []
        });
        panel.onDidDispose(() => { panel = undefined; });
      }
      panel.webview.html = reportHtml(data.report, data.scope);
      panel.reveal();
    } catch (err) {
      output.clear();
      const code = typeof err?.code === 'number' ? String(err.code)
        : typeof err?.code === 'string' && /^[A-Z0-9_]{1,40}$/.test(err.code) ? err.code : '';
      const issue = err instanceof SyntaxError || err?.message?.startsWith('The bundled diagnostic engine returned')
        ? 'The bundled scanner returned a report this extension could not read.'
        : 'The bundled scanner did not complete. Make sure the extension matches your Windows architecture and the project folder can be read.';
      output.appendLine(issue + (code ? ' (' + code + ')' : ''));
      const action = await vscode.window.showErrorMessage(issue, 'Show Diagnostic Log');
      if (action === 'Show Diagnostic Log') showOutput();
    } finally {
      activeScan = false;
    }
  }

  context.subscriptions.push(
    vscode.commands.registerCommand('windowsSetupDoctor.scan', scan),
    vscode.commands.registerCommand('windowsSetupDoctor.showOutput', showOutput)
  );
  return {scan, showOutput};
}

function activate(context) {
  return setup(require('vscode'), context);
}

module.exports = {activate, setup, engineArgs, isLocalWindowsPath, scanNative};
