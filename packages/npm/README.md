# Windows Setup Doctor for Node.js

Use the [Windows Setup Doctor](https://github.com/uniqueopensource/windowssetupdoctor) scan in Node programs, or read saved reports on any platform. The scanner reads local configuration and reports suggestions without applying them. Report data can include local paths. Review before sharing.

```js
import { readFileSync } from 'node:fs';
import { parseReport, scan } from '@unique50101/windowssetupdoctor';

const saved = parseReport(readFileSync('doctor.json', 'utf8'));
const report = await scan({ workspace: process.cwd() });
console.log(report.findings);
```

`scan()` runs the bundled Windows x64/Arm64 native scanner if packaged with this release. Otherwise it looks on your Windows PATH, ignoring relative entries and project-local binaries. To use a particular separately installed scanner, pass `executable` as its absolute path. Only supply executables you trust. There are no postinstall scripts or downloads.

```text
windowssetupdoctor scan --workspace . --json
windowssetupdoctor read doctor.json
```

For a clean-machine diagnosis, use the standalone Windows ZIP from GitHub Releases. The Node adapter needs a working Node install.
