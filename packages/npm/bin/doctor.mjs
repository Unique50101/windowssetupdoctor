#!/usr/bin/env node
import { readFileSync } from 'node:fs';
import { parseArgs } from 'node:util';
import { parseReport, scan } from '../index.mjs';

const usage = `Usage: windowssetupdoctor [scan] [--workspace <folder>] [--exe <absolute-path>] [--editor-python <absolute-path>] [--redact] [--json]
       windowssetupdoctor read <report.json> [--json]
       windowssetupdoctor --version`;

function show(report, json) {
  if (json) {
    console.log(JSON.stringify(report, null, 2));
    return;
  }
  if (!report.findings.length) console.log('No findings in the checks that ran.');
  for (const item of report.findings) {
    // Reports can be imported from others; replace terminal control characters.
    const clean = (value) => value.replace(/[\u0000-\u001f\u007f-\u009f]/g, ' ');
    console.log(`[${clean(item.severity)}] ${clean(item.title)}: ${clean(item.detail)}`);
    if (item.fix) console.log(`  Suggested fix: ${clean(item.fix)}`);
  }
}

try {
  const { values, positionals } = parseArgs({
    allowPositionals: true,
    options: {
      workspace: { type: 'string' }, exe: { type: 'string' }, 'editor-python': { type: 'string' },
      json: { type: 'boolean' }, redact: { type: 'boolean' }, help: { type: 'boolean', short: 'h' }, version: { type: 'boolean' },
    },
  });
  if (values.help) {
    console.log(usage);
  } else if (values.version) {
    console.log(JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8')).version);
  } else if (positionals[0] === 'read' && positionals.length === 2) {
    // Bound reads even for untrusted input files. Read one extra byte to detect oversize files.
    const { open, constants } = await import('node:fs/promises');
    const handle = await open(positionals[1], constants.O_RDONLY | (constants.O_NONBLOCK ?? 0));
    try {
      if (!(await handle.stat()).isFile()) throw new Error('The report must be a regular file.');
      const data = Buffer.alloc(4 * 1024 * 1024 + 1);
      let length = 0;
      while (length < data.length) {
        const { bytesRead } = await handle.read({ buffer: data, offset: length, length: data.length - length });
        if (!bytesRead) break;
        length += bytesRead;
      }
      if (length === data.length) throw new Error('Report exceeds 4 MiB.');
      show(parseReport(data.subarray(0, length).toString('utf8')), values.json);
    } finally {
      await handle.close();
    }
  } else if (positionals.length === 0 || (positionals.length === 1 && positionals[0] === 'scan')) {
    show(await scan({ executable: values.exe, workspace: values.workspace, editorPython: values['editor-python'], redact: values.redact }), values.json);
  } else {
    throw new Error(usage);
  }
} catch (error) {
  console.error(String(error.message).replace(/[^\u0020-\u007e\r\n\t]/g, '?'));
  process.exitCode = 1;
}
