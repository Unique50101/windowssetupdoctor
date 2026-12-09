import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

from windows_setup_doctor import load_report, parse_report, scan

REPORT = {
    "schemaVersion": 1,
    "workspace": "fixture",
    "platform": "windows",
    "findings": [{"code": "NODE", "title": "Different Node", "severity": "warning", "fix": "", "detail": "fixture"}],
}

class AdapterTests(unittest.TestCase):
    def test_schema(self):
        self.assertEqual(parse_report(json.dumps(REPORT)), REPORT)
        self.assertEqual(parse_report(("\ufeff" + json.dumps(REPORT)).encode()), REPORT)
        with self.assertRaises(ValueError):
            parse_report(json.dumps(REPORT | {"schemaVersion": True}))
        with self.assertRaises(ValueError):
            parse_report(json.dumps(REPORT | {"findings": [{"code": "missing"}]}))

    def test_saved_report_and_cli(self):
        with tempfile.TemporaryDirectory() as directory:
            file = Path(directory) / "saved report.json"
            file.write_text(json.dumps(REPORT))
            self.assertEqual(load_report(file), REPORT)
            run = subprocess.run([sys.executable, "-m", "windows_setup_doctor", "read", str(file)], capture_output=True, check=True)
            self.assertEqual(json.loads(run.stdout), REPORT)
            file.write_bytes(b"x" * (4 * 1024 * 1024 + 1))
            with self.assertRaisesRegex(ValueError, "4 MiB"):
                load_report(file)

    @unittest.skipIf(sys.platform == "win32", "Test fixture is a POSIX launcher; Windows needs a native fixture")
    def test_native_adapter(self):
        with tempfile.TemporaryDirectory() as directory:
            file = Path(directory) / "trusted fixture"
            workspace = Path(directory) / "a folder & more"
            file.write_text(
                "#!/bin/sh\ntest \"$1\" = scan && test \"$2\" = --workspace && "
                f"test \"$3\" = '{workspace}' && test \"$4\" = --format && test \"$5\" = json || exit 12\n"
                f"printf '%s' '{json.dumps(REPORT)}'\n"
            )
            file.chmod(0o700)
            self.assertEqual(scan(workspace, executable=file), REPORT)
            with self.assertRaisesRegex(ValueError, "absolute"):
                scan(workspace, executable=file, editor_python="unsafe-relative")
            with self.assertRaisesRegex(ValueError, "Timeout"):
                scan(workspace, executable=file, timeout=0)

    def test_rejects_relative_executable(self):
        with self.assertRaisesRegex(ValueError, "absolute"):
            scan(executable="unsafe-relative")


if __name__ == "__main__":
    unittest.main()
