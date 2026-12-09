'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const {mkdtemp, writeFile, rm} = require('node:fs/promises');
const {tmpdir} = require('node:os');
const {setup, engineArgs, isLocalWindowsPath, scanNative} = require('../extension');
const {parseReport, reportHtml, plainText} = require('../report');

const folderPath = 'C:\\Users\\dev\\source\\demo & tools';
const interpreterPath = 'C:\\Python312\\python.exe';
const localFolder = {name: 'Demo', uri: {scheme: 'file', fsPath: folderPath}};
const fixture = JSON.stringify({
  schemaVersion: 1, platform: 'windows', workspace: folderPath,
  tools: [{name: 'Python', path: interpreterPath, version: '3.12.9', evidence: 'Windows file version'}],
  projectNode: {engines: '>=22', nvmrc: '22'},
  findings: [{code: 'PYTHON_MISMATCH', severity: 'warning', title: 'Python selections differ',
    detail: 'VS Code selected 3.12, while PATH resolves 3.11.', fix: 'Choose the same interpreter.'}]
});
const context = () => ({subscriptions: [], asAbsolutePath: p => path.resolve('sample-extension', p)});

function fakeVSCode() {
  const commands = new Map();
  const messages = [];
  const output = {
    text: '', visible: false,
    clear() { this.text = ''; }, appendLine(text) { this.text += text + '\n'; },
    show(value) { this.visible = value; }, dispose() {}
  };
  const webviews = [];
  const progress = {isCancellationRequested: false, onCancellationRequested: () => ({dispose() {}})};
  const editor = {
    env: {remoteName: undefined},
    workspace: {isTrusted: true, workspaceFolders: [localFolder], getWorkspaceFolder() { return localFolder; }},
    extensions: {getExtension: () => undefined},
    ProgressLocation: {Notification: 15},
    ViewColumn: {Active: -1},
    commands: {registerCommand(id, fn) { commands.set(id, fn); return {dispose() { commands.delete(id); }}; }},
    window: {
      createOutputChannel: () => output,
      createWebviewPanel(id, title, column, options) {
        const panel = {webview: {html: ''}, id, title, column, options, revealed: 0,
          onDidDispose(fn) { this.dispose = fn; },
          reveal() { this.revealed++; }};
        webviews.push(panel);
        return panel;
      },
      withProgress: (_options, handler) => handler({},progress),
      showInformationMessage: async text => messages.push({type: 'info', text}),
      showWarningMessage: async text => messages.push({type: 'warning', text}),
      showErrorMessage: async text => { messages.push({type: 'error', text}); },
      showQuickPick: async items => items[0]
    }
  };
  return {editor, commands, messages, output, webviews, progress};
}

test('the registered scan command sends literal arguments and renders the native report', async () => {
  const mock = fakeVSCode();
  const calls = [];
  mock.editor.extensions.getExtension = id => {
    assert.equal(id, 'ms-python.python');
    return {isActive: true, exports: {environments: {getActiveEnvironmentPath: uri => {
      assert.equal(uri.fsPath, folderPath);
      return {path: interpreterPath};
    }}}};
  };
  setup(mock.editor, context(), {platform: 'win32', exists: () => true,
    run: async (exe, args, signal) => { calls.push({exe,args,signal}); return fixture; }});
  await mock.commands.get('windowsSetupDoctor.scan')();
  assert.equal(calls.length, 1);
  assert.match(calls[0].exe, /[\\/]bin[\\/]windowssetupdoctor\.exe$/);
  assert.deepEqual(calls[0].args, ['scan','--workspace',folderPath,'--format','json','--source','vscode-extension-host','--editor-python',interpreterPath]);
  assert.ok(calls[0].signal instanceof AbortSignal);
  assert.match(mock.webviews[0].webview.html, /Python selections differ/);
  assert.match(mock.webviews[0].webview.html, /3\.12\.9/);
  assert.match(mock.webviews[0].webview.html, /Windows file version/);
  assert.match(mock.webviews[0].webview.html, /Project Node requirements/);
  assert.match(mock.webviews[0].webview.html, /&gt;=22/);
  assert.match(mock.webviews[0].webview.html, /Microsoft Python extension/);
  assert.deepEqual(mock.webviews[0].options, {enableScripts: false, enableCommandUris: false, localResourceRoots: []});
  assert.match(mock.output.text, /PATH inspected: VS Code extension host/);
  mock.commands.get('windowsSetupDoctor.showOutput')();
  assert.equal(mock.output.visible, true);
});

test('the same report tab is reused until disposed', async () => {
  const mock = fakeVSCode();
  setup(mock.editor, context(), {platform: 'win32', exists: () => true, run: async () => fixture});
  const scan = mock.commands.get('windowsSetupDoctor.scan');
  await scan(); await scan();
  assert.equal(mock.webviews.length, 1);
  assert.equal(mock.webviews[0].revealed, 2);
  mock.webviews[0].dispose();
  await scan();
  assert.equal(mock.webviews.length, 2);
});

test('ineligible environments never launch the scanner', async () => {
  for (const [platform, remoteName, trusted, pattern] of [
    ['linux', undefined, true, /local Windows/],
    ['win32', 'wsl', true, /local Windows/],
    ['win32', undefined, false, /Restricted Mode/]
  ]) {
    const mock = fakeVSCode();
    mock.editor.env.remoteName = remoteName;
    mock.editor.workspace.isTrusted = trusted;
    setup(mock.editor, context(), {platform, exists: () => true, run: async () => assert.fail('native process launched')});
    await mock.commands.get('windowsSetupDoctor.scan')();
    assert.match(mock.messages[0].text, pattern);
    assert.equal(mock.webviews.length, 0);
  }
});

test('unsupported folder URIs, cancellation and unavailable engine stop before execution', async () => {
  for (const [folder, exists, cancel, message] of [
    [{name: 'Remote', uri: {scheme:'vscode-remote', fsPath: '/tmp'}}, true, false, /open a folder/i],
    [localFolder, false, false, /scanner is missing/i],
    [localFolder, true, true, null]
  ]) {
    const mock = fakeVSCode();
    mock.editor.workspace.workspaceFolders = [folder];
    mock.progress.isCancellationRequested = cancel;
    setup(mock.editor, context(), {platform: 'win32', exists: () => exists, run: async () => assert.fail('native process launched')});
    await mock.commands.get('windowsSetupDoctor.scan')();
    if (message) assert.match(mock.messages[0].text,message);
    else assert.equal(mock.messages.length,0);
  }
});

test('mid-scan cancellation reaches the process signal and does not display an error', async () => {
  const mock = fakeVSCode();
  let cancel;
  let disposed = false;
  mock.progress.onCancellationRequested = fn => {cancel=fn; return {dispose() {disposed=true; }};};
  setup(mock.editor, context(), {platform:'win32', exists: () => true, run: async (_exe,_args,signal) => {
    cancel();
    assert.equal(signal.aborted,true);
    throw new Error('Cancelled process');
  }});
  await mock.commands.get('windowsSetupDoctor.scan')();
  assert.equal(mock.messages.length,0);
  assert.equal(mock.webviews.length,0);
  assert.equal(disposed,true);
});

test('multi-root picks only a supported local folder and skips an unconfirmed editor selection', async () => {
  const mock = fakeVSCode();
  const localOther = {name:'Other',uri:{scheme:'file',fsPath:'D:\\Other'}};
  mock.editor.workspace.workspaceFolders = [
    {name: 'Network', uri:{scheme:'file',fsPath:'\\\\server\\share'}}, localFolder, localOther
  ];
  mock.editor.window.showQuickPick = async items => {
    assert.deepEqual(items.map(i=>i.label),['Demo','Other']);
    return items[1];
  };
  mock.editor.extensions.getExtension = () => ({isActive:false,activate: () => assert.fail('optional extension forcibly activated')});
  setup(mock.editor, context(), {platform:'win32', exists: () => true, run: async (_exe,args) => {
    assert.deepEqual(args, ['scan','--workspace','D:\\Other','--format','json','--source','vscode-extension-host']);
    return fixture;
  }});
  await mock.commands.get('windowsSetupDoctor.scan')();
  assert.match(mock.webviews[0].webview.html,/Not confirmed/);
});

test('malformed and wrong-version reports are rejected without leaking raw output', async () => {
  assert.throws(() => parseReport('{"schemaVersion":2,"findings":[]}'), /unsupported/);
  assert.throws(() => parseReport('{"schemaVersion":1,"findings":[null]}'), /incomplete/);
  const mock = fakeVSCode();
  setup(mock.editor, context(), {platform:'win32',exists:()=>true,run:async()=> 'private message not JSON'});
  await mock.commands.get('windowsSetupDoctor.scan')();
  assert.match(mock.messages[0].text,/could not read/);
  assert.doesNotMatch(mock.output.text,/private message/);
});

test('untrusted fields are escaped and empty results are explicit', () => {
  const report = parseReport(JSON.stringify({schemaVersion:1,findings:[{
    title:'<script>bad</script>\u202E',severity:'__proto__',fix:'<a href="command:exit">x</a>'
  }]}));
  assert.equal(report.findings[0].severity,'info');
  assert.match(report.findings[0].title,/\uFFFD/);
  const scope = {folder:'<b>workspace</b>',pythonSource:'"<root>"'};
  const rendered=reportHtml(report,scope);
  assert.doesNotMatch(rendered,/<script>|<a href="command:exit">|<b>workspace<\/b>/);
  assert.match(rendered,/&lt;script&gt;/);
  assert.match(rendered,/default-src 'none'/);
  assert.match(plainText(parseReport('{"schemaVersion":1,"findings":null}'),scope),/No issues found by the current checks/);
});

test('only local absolute Windows paths pass and no CLI argument is composed into a command', () => {
  for (const value of ['C:\\Example Folder\\bin', 'd:/example/path', '\\\\?\\C:\\Long Path']) assert.equal(isLocalWindowsPath(value),true,value);
  for (const value of ['.\\bin', 'C:relative', '\\\\server\\share\\app.exe','C:\\a\0b','cmd.exe',null]) assert.equal(isLocalWindowsPath(value),false,value);
  assert.deepEqual(engineArgs('C:\\folder & echo DEMO',null),['scan','--workspace','C:\\folder & echo DEMO','--format','json','--source','vscode-extension-host']);
});

test('native transport preserves arguments and uses the binary directory for cwd', async t => {
  const dir = await mkdtemp(path.join(tmpdir(),'wsd transport '));
  t.after(()=>rm(dir,{force:true,recursive:true}));
  const script = path.join(dir,'args.js');
  await writeFile(script,"process.stdout.write(JSON.stringify({ cwd: process.cwd(), args: process.argv.slice(2) }));");
  const args=['C:\\folder & expected', '"escaped"'];
  const result=JSON.parse(await scanNative(process.execPath,[script,...args],new AbortController().signal));
  assert.deepEqual(result.args,args);
  assert.equal(result.cwd,path.dirname(process.execPath));
});
