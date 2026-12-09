import assert from 'node:assert/strict';
import { mkdtemp, writeFile, rm } from 'node:fs/promises';
import { spawnSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import test from 'node:test';
import { parseReport, scanArguments, scan, resolveExecutable } from '../index.mjs';

const report = { schemaVersion: 1, platform: 'windows', workspace: 'fixture', tools: {}, findings: [
  { code: 'PY-MISMATCH', severity: 'warning', title: 'Different Python', detail: 'fixture', fix: 'Pick matching Python' }
] };

test('parses report and rejects wrong shape or a missing finding field', () => {
  assert.deepEqual(parseReport(JSON.stringify(report)), report);
  assert.deepEqual(parseReport('\ufeff' + JSON.stringify(report)), report);
  assert.throws(() => parseReport('{}'), /schema/);
  assert.throws(() => parseReport(JSON.stringify({...report, findings: [{code:'ERR'}]})), /schema/);
});

test('keeps workspace with spaces as one argument; rejects relative interpreter', () => {
  assert.deepEqual(scanArguments({ workspace: 'my folder' }), ['scan','--workspace', resolve('my folder'),'--format','json']);
  assert.throws(() => scanArguments({ editorPython: 'unsafe-relative' }), /absolute/);
  assert.throws(() => resolveExecutable('unsafe-relative'), /absolute/);
});

test('executes a disposable trusted fixture without a shell', { skip: process.platform === 'win32' }, async (t) => {
  const temp = await mkdtemp(join(tmpdir(), 'wsd-npm-'));
  t.after(() => rm(temp, { recursive: true, force: true }));
  const executable = join(temp, 'native fixture');
  const workspace = join(temp, 'work & more');
  await writeFile(executable, "#!/bin/sh\ntest \"$1\" = scan && test \"$2\" = --workspace && test \"$3\" = '" + workspace + "' && test \"$4\" = --format && test \"$5\" = json || exit 12\nprintf '%s' '" + JSON.stringify(report) + "'\n", { mode: 0o700 });
  assert.deepEqual(await scan({ executable, workspace }), report);
  await assert.rejects(() => scan({ executable, timeoutMs: 0 }), /Timeout/);
});

test('CLI reads a saved report and supports --version', async (t) => {
  const temp = await mkdtemp(join(tmpdir(), 'wsd-cli-'));
  t.after(() => rm(temp, { recursive: true, force: true }));
  const file = join(temp, 'report.json');
  await writeFile(file, JSON.stringify(report));
  const cli = new URL('../bin/doctor.mjs', import.meta.url);
  const run = (...args) => spawnSync(process.execPath, [decodeURI(cli.pathname).replace(/^\/(?=[A-Za-z]:)/, ''), ...args], { encoding: 'utf8' });
  const result = run('read', file, '--json');
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(JSON.parse(result.stdout), report);
  assert.equal(run('--version').stdout.trim(), '1.0.0');
});
