'use strict';

const {randomBytes} = require('node:crypto');

const SEVERITY = Object.freeze({error: 'Error', warning: 'Warning', info: 'Note'});
const SEVERITY_KEYS = new Map([
  ['error', 'error'], ['high', 'error'],
  ['warning', 'warning'], ['warn', 'warning'], ['medium', 'warning'],
  ['info', 'info'], ['low', 'info']
]);

function safeText(value, max = 2000) {
  return typeof value === 'string'
    ? value.slice(0, max).replace(/[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F\u061C\u200E\u200F\u202A-\u202E\u2066-\u2069]/g, '\uFFFD')
    : '';
}

function escapeHtml(value) {
  return value.replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
}

function parseReport(text) {
  const report = JSON.parse(text);
  if (!report || report.schemaVersion !== 1 || (report.findings !== null && !Array.isArray(report.findings))) {
    throw new Error('The bundled diagnostic engine returned an unsupported report.');
  }
  const findings = (report.findings ?? []).slice(0, 200).map(finding => {
    if (!finding || typeof finding.title !== 'string') {
      throw new Error('The bundled diagnostic engine returned an incomplete finding.');
    }
    const severity = SEVERITY_KEYS.get(String(finding.severity ?? '').toLowerCase()) || 'info';
    return {
      severity,
      title: safeText(finding.title, 256),
      detail: safeText(finding.detail),
      fix: safeText(finding.fix),
      code: safeText(finding.code, 128)
    };
  });
  const tools = [];
  if (Array.isArray(report.tools)) {
    for (const tool of report.tools.slice(0, 40)) {
      if (!tool || typeof tool !== 'object') continue;
      const name = safeText(tool.name || tool.id || tool.command, 100);
      const path = safeText(tool.path || tool.resolvedPath || tool.selectedPath);
      const version = safeText(tool.version, 128);
      const evidence = safeText(tool.evidence || tool.status, 128);
      if (name) tools.push({name, path, version, evidence});
    }
  }
  const projectNode = [
    ['package.json engines.node', safeText(report.projectNode?.engines, 256)],
    ['.nvmrc', safeText(report.projectNode?.nvmrc, 256)],
    ['.node-version', safeText(report.projectNode?.nodeVersion, 256)]
  ].filter(([, requirement]) => requirement);
  return {platform: safeText(report.platform, 128), workspace: safeText(report.workspace), findings, tools, projectNode,
    truncated: (report.findings?.length ?? 0) > findings.length};
}

function plainText(report, scope) {
  const lines = ['Windows Setup Doctor', 'Folder: ' + scope.folder, 'PATH inspected: VS Code extension host',
    'VS Code Python selection: ' + scope.pythonSource, ''];
  if (!report.findings.length) lines.push('No issues found by the current checks.');
  for (const finding of report.findings) {
    lines.push(SEVERITY[finding.severity] + ': ' + finding.title + (finding.code ? ' [' + finding.code + ']' : ''));
    if (finding.detail) lines.push(finding.detail);
    if (finding.fix) lines.push('Suggested next step: ' + finding.fix);
    lines.push('');
  }
  if (report.truncated) lines.push('Only the first 200 findings are shown.', '');
  if (report.tools.length) {
    lines.push('Detected tools:');
    for (const tool of report.tools) lines.push([tool.name, tool.version, tool.evidence, tool.path || 'not found'].filter(Boolean).join(' | '));
  }
  if (report.projectNode.length) {
    lines.push('', 'Project Node requirements:');
    for (const [file, requirement] of report.projectNode) lines.push(file + ': ' + requirement);
  }
  return lines.join('\n');
}

function reportHtml(report, scope) {
  const h = value => escapeHtml(safeText(value));
  const nonce = randomBytes(16).toString('base64');
  const counts = report.findings.reduce((out, item) => {
    out[item.severity]++;
    return out;
  }, {error: 0, warning: 0, info: 0});
  const badges = Object.entries(counts).map(([key, val]) =>
    '<span class="badge ' + key + '">' + val + ' ' + SEVERITY[key].toLowerCase() + (val === 1 ? '' : 's') + '</span>').join('');
  const findings = report.findings.map(f =>
    '<article class="finding ' + f.severity + '"><div class="severity">' + SEVERITY[f.severity] + '</div><h3>' + h(f.title) + '</h3>' +
    (f.detail ? '<p>' + h(f.detail) + '</p>' : '') +
    (f.fix ? '<section class="next"><h4>Suggested next step</h4><p>' + h(f.fix) + '</p></section>' : '') +
    (f.code ? '<div class="code"><code>' + h(f.code) + '</code></div>' : '') + '</article>').join('');
  const tools = report.tools.map(t =>
    '<tr><th scope="row">' + h(t.name) + '</th><td>' + h(t.version || '\u2014') + '</td><td>' + h(t.evidence || '\u2014') +
    '</td><td><code>' + h(t.path || 'Not found') + '</code></td></tr>').join('');
  const requirements = report.projectNode.map(([file, requirement]) =>
    '<tr><th scope="row"><code>' + h(file) + '</code></th><td><code>' + h(requirement) + '</code></td></tr>').join('');
  return '<!doctype html><html lang="en"><head><meta charset="utf-8">' +
    '<meta name="viewport" content="width=device-width,initial-scale=1">' +
    '<meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'nonce-' + nonce + '\';">' +
    '<title>Windows Setup Doctor</title><style nonce="' + nonce + '">' +
    'body{margin:0;background:var(--vscode-editor-background);color:var(--vscode-editor-foreground);' +
    'font:var(--vscode-font-weight,400) var(--vscode-font-size,13px) var(--vscode-font-family,system-ui);line-height:1.6}' +
    'main{max-width:960px;margin:0 auto;padding:clamp(18px,4vw,48px)}' +
    'header{padding-bottom:22px;border-bottom:1px solid var(--vscode-panel-border)}' +
    '.brand,.severity{font-size:.78rem;text-transform:uppercase;font-weight:700;letter-spacing:.12em}' +
    '.brand,.muted,.code{color:var(--vscode-descriptionForeground)}' +
    'h1{font-size:clamp(1.6rem,4vw,2.3rem);line-height:1.2;margin:.35em 0}.badges{display:flex;flex-wrap:wrap;gap:8px;margin-top:15px}' +
    '.badge{border:1px solid currentColor;border-radius:999px;padding:3px 10px}' +
    'h2{font-size:1.2rem;margin:28px 0 12px}h3{font-size:1.03rem;margin:3px 0}h4{margin:0}' +
    '.error{--tone:var(--vscode-errorForeground)}.warning{--tone:var(--vscode-editorWarning-foreground)}.info{--tone:var(--vscode-editorInfo-foreground)}' +
    '.badge,.severity{color:var(--tone,var(--vscode-editor-foreground))}' +
    '.finding{padding:15px 17px;border:1px solid var(--vscode-panel-border);border-inline-start:3px solid var(--tone,var(--vscode-focusBorder));border-radius:6px;margin:10px 0}' +
    '.finding p,code{overflow-wrap:anywhere;white-space:pre-wrap}p{margin:.5em 0}.next{background:var(--vscode-textBlockQuote-background);padding:9px 12px;margin-top:12px}' +
    '.code{font-size:.8em;margin-top:8px}.scope{margin-top:15px;overflow-wrap:anywhere}.scope p{margin:.25em 0}' +
    '.table-wrap{overflow:auto}table{border-collapse:collapse;text-align:start;width:100%}th,td{text-align:start;padding:8px 10px;border-bottom:1px solid var(--vscode-panel-border)}' +
    'footer{margin-top:25px;color:var(--vscode-descriptionForeground)}' +
    '</style></head><body><main><header><div class="brand">UniqueOSS · Local diagnostics</div>' +
    '<h1>Windows Setup Doctor</h1><p class="muted">A read-only check of this project’s Windows development setup.</p>' +
    '<div class="badges" aria-label="Finding counts">' + badges + '</div><div class="scope">' +
    '<p><strong>Folder:</strong> <code>' + h(scope.folder) + '</code></p>' +
    '<p><strong>PATH inspected:</strong> VS Code extension host, not the current terminal</p>' +
    '<p><strong>VS Code Python selection:</strong> ' + h(scope.pythonSource) + '</p></div></header>' +
    '<section><h2>Findings</h2>' + (findings || '<p>No issues found by the current checks.</p>') +
    (report.truncated ? '<p>Only the first 200 findings are shown.</p>' : '') + '</section>' +
    (tools ? '<section><h2>Detected tools</h2><div class="table-wrap"><table><thead><tr><th>Tool</th><th>Version</th><th>Version evidence</th><th>Resolved path</th></tr></thead><tbody>' + tools + '</tbody></table></div></section>' : '') +
    (requirements ? '<section><h2>Project Node requirements</h2><div class="table-wrap"><table><thead><tr><th>Declaration</th><th>Requirement</th></tr></thead><tbody>' + requirements + '</tbody></table></div></section>' : '') +
    '<footer>Nothing was changed or sent. Run the standalone CLI in PowerShell to inspect that shell’s PATH.</footer></main></body></html>';
}

module.exports = {parseReport, reportHtml, plainText, safeText};
