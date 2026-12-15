"""Stable documentation follows documentation/stable, not the highest number."""
import tempfile
import unittest
from pathlib import Path

import assemble


def site(root):
    page = root / "site"
    page.mkdir()
    (page / "index.html").write_text("<p>preview</p>\n")
    (page / "404.html").write_text("missing\n")
    return page


def archive(root, version):
    item = root / "archives" / version
    item.mkdir(parents=True)
    (item / "index.html").write_text(version + "\n")
    return item


class StablePointerTest(unittest.TestCase):
    def test_older_pointer_survives_a_newer_archive(self):
        with tempfile.TemporaryDirectory() as raw:
            root = Path(raw)
            site_dir = site(root)
            archive(root, "0.3.1")
            archive(root, "0.3.2")
            (root / "stable").write_text("0.3.1\n")
            output = root / "public"
            assemble.assemble(site_dir, output, "", root / "archives")
            self.assertEqual((output / "stable").readlink().name, "0.3.1")
            (root / "stable").write_text("0.3.2\n")
            output2 = root / "public-next"
            assemble.assemble(site_dir, output2, "", root / "archives")
            self.assertEqual((output2 / "stable").readlink().name, "0.3.2")

    def test_prerelease_archive_is_rejected(self):
        with tempfile.TemporaryDirectory() as raw:
            root = Path(raw)
            archive(root, "0.3.2-rc.1")
            (root / "stable").write_text("0.3.1\n")
            with self.assertRaises(ValueError):
                assemble.assemble(site(root), root / "public", "", root / "archives")

    def test_release_build_can_become_stable_without_an_archive(self):
        with tempfile.TemporaryDirectory() as raw:
            root = Path(raw)
            archive(root, "0.3.1")
            (root / "stable").write_text("0.3.2\n")
            output = root / "public"
            assemble.assemble(site(root), output, "0.3.2", root / "archives")
            self.assertEqual((output / "stable").readlink().name, "0.3.2")
            self.assertTrue((output / "preview").exists() is False)
            self.assertTrue((output / "0.3.2" / "index.html").is_file())


if __name__ == "__main__":
    unittest.main()
