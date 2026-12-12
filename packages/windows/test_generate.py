import hashlib
import json
from pathlib import Path
import re
import struct
from tempfile import TemporaryDirectory
import unittest
import xml.etree.ElementTree as ET
import zipfile

from generate import generate


def make_zip(path, arch, bad_filename=None):
    binary = bytearray(80)
    binary[0:2] = b"MZ"
    struct.pack_into("<I", binary, 60, 64)
    binary[64:68] = b"PE\x00\x00"
    struct.pack_into("<H", binary, 68, arch)
    with zipfile.ZipFile(path, "w") as archive:
        archive.writestr("windowssetupdoctor.exe", binary)
        if bad_filename:
            archive.writestr(bad_filename, b"")


class ManifestTests(unittest.TestCase):
    def test_reuses_published_asset_names_and_checksums(self):
        with TemporaryDirectory() as temp:
            root = Path(temp)
            x64 = root / "cli-x64.zip"
            arm64 = root / "cli-arm64.zip"
            make_zip(x64, 0x8664)
            make_zip(arm64, 0xAA64)
            generate("1.0.0", x64, arm64, root)
            scoop = json.loads((root / "scoop/bucket/windowssetupdoctor.json").read_text())
            winget = next(root.glob("winget/**/*.installer.yaml")).read_text()
            choco = (root / "chocolatey/tools/chocolateyinstall.ps1").read_text()
            self.assertEqual(scoop["bin"], "windowssetupdoctor.exe")
            for path, arch in [(x64, "64bit"), (arm64, "arm64")]:
                digest = hashlib.sha256(path.read_bytes()).hexdigest()
                url = "https://github.com/Unique50101/windowssetupdoctor/releases/download/v1.0.0/" + path.name
                self.assertEqual(scoop["architecture"][arch], {"url": url, "hash": digest})
                self.assertIn(url, winget)
                self.assertIn(digest.upper(), winget)
                self.assertIn(url, choco)
                self.assertIn(digest, choco)
            ET.parse(root / "chocolatey/windowssetupdoctor.nuspec")

    def test_chocolatey_downloads_use_inline_architecture_checksum_pairs(self):
        with TemporaryDirectory() as temp:
            root = Path(temp)
            x64 = root / "cli-x64.zip"
            arm64 = root / "cli-arm64.zip"
            make_zip(x64, 0x8664)
            make_zip(arm64, 0xAA64)
            generate("1.0.0", x64, arm64, root)
            script = (root / "chocolatey/tools/chocolateyinstall.ps1").read_text()
            invocations = re.findall(
                r"(?m)^\s*(9|12) \{\n"
                r"\s*Install-ChocolateyZipPackage -PackageName 'windowssetupdoctor' "
                r"-Url '([^']+)' -Checksum '([0-9a-f]{64})' -ChecksumType 'sha256' ",
                script,
            )
            origin = "https://github.com/Unique50101/windowssetupdoctor/releases/download/v1.0.0/"
            expected = [
                (code, origin + path.name, hashlib.sha256(path.read_bytes()).hexdigest())
                for code, path in (("9", x64), ("12", arm64))
            ]
            self.assertEqual(invocations, expected)
            self.assertEqual(script.count("Install-ChocolateyZipPackage "), len(expected))

    def test_pins_chocolatey_source_to_generator_commit(self):
        with TemporaryDirectory() as temp:
            root = Path(temp)
            x64 = root / "cli-x64.zip"
            arm64 = root / "cli-arm64.zip"
            make_zip(x64, 0x8664)
            make_zip(arm64, 0xAA64)
            revision = "a" * 40
            generate("1.0.0", x64, arm64, root, chocolatey_source_sha=revision)
            metadata = ET.parse(root / "chocolatey/windowssetupdoctor.nuspec")
            self.assertEqual(
                metadata.findtext(".//{*}packageSourceUrl"),
                f"https://github.com/Unique50101/windowssetupdoctor/tree/{revision}/packages/windows",
            )
            with self.assertRaisesRegex(ValueError, "full lowercase Git commit SHA"):
                generate("1.0.0", x64, arm64, root, chocolatey_source_sha="main")

    def test_rejects_wrong_arch_and_unsafe_paths(self):
        with TemporaryDirectory() as temp:
            root = Path(temp)
            x64 = root / "cli-x64.zip"
            arm64 = root / "cli-arm64.zip"
            make_zip(x64, 0xAA64)
            make_zip(arm64, 0xAA64)
            with self.assertRaisesRegex(ValueError, "wrong architecture"):
                generate("1.0.0", x64, arm64, root)
            make_zip(x64, 0x8664, "../not-normal")
            with self.assertRaisesRegex(ValueError, "Unexpected"):
                generate("1.0.0", x64, arm64, root)
            with self.assertRaisesRegex(ValueError, "stable version"):
                generate("1.0.0-beta", x64, arm64, root)
