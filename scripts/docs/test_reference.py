import re
import unittest
from pathlib import Path
from unittest.mock import patch

import reference
import yaml

ROOT = Path(__file__).resolve().parents[2]


class EnvironmentReferenceTest(unittest.TestCase):
    def test_retention_defaults_match_compose_and_example(self):
        rendered = reference.environment(ROOT)
        example = (ROOT / ".env.example").read_text()
        settings = dict(re.findall(r"^# (AFLOW_\w+_RETENTION)=(.+)$", example, re.M))
        self.assertEqual(len(settings), 4)
        self.assertIn("| `AFLOW_S3_REGION` | Строка | `us-east-1` |", rendered)
        for key, default in settings.items():
            with self.subTest(key=key):
                self.assertIn(f"| `{key}` | Интервал Go | `{default}` |", rendered)
                for compose in ("compose.yaml", "compose.external-db.yaml"):
                    template = (ROOT / "deploy/server" / compose).read_text()
                    self.assertIn(f"{key}: ${{{key}:-}}", template)

    def test_unknown_reader_still_fails(self):
        read_text = Path.read_text

        def add_reader(path, *args, **kwargs):
            source = read_text(path, *args, **kwargs)
            if path.name == "config.go":
                source += '\nreadNewConfig(env, "AFLOW_TEST_UNKNOWN2")\n'
            return source

        with patch.object(Path, "read_text", add_reader):
            with self.assertRaisesRegex(ValueError, "Unknown Go config readers.*AFLOW_TEST_UNKNOWN2"):
                reference.environment(ROOT)

    def test_openapi_does_not_allow_duplicate_paths(self):
        with self.assertRaisesRegex(ValueError, "Duplicate YAML key"):
            yaml.load("paths:\n  /jobs: {}\n  /jobs: {}\n", Loader=reference.UniqueKeyLoader)


if __name__ == "__main__":
    unittest.main()
