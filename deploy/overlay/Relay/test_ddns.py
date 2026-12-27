import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import node


class AddressTest(unittest.TestCase):
    def test_change(self):
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp) / "turnserver.conf"
            current = Path(tmp) / "current"
            state.write_text(node.config({"address": "8.8.8.8", "secret": "a"*43}, "10.0.0.2", False))
            state.with_suffix(".id").write_text("local")
            original = state.read_text()
            with patch.object(node, "STATE", state), patch.dict(os.environ,
                    SHARKODE_RELAY_DDNS="mock", SHARKODE_RELAY_BIND_IPV4="10.0.0.2",
                    SHARKODE_NODE_FILE=str(current)), patch.object(node.socket, "gethostbyname") as dns:
                dns.return_value = "8.8.8.8"
                self.assertFalse(node.sync_address())
                dns.return_value = "1.1.1.1"
                self.assertTrue(node.sync_address())
                self.assertFalse(node.sync_address())
                self.assertEqual(current.read_text(), "local 1.1.1.1")
                self.assertEqual(state.read_text(), original.replace("8.8.8.8", "1.1.1.1"))
                dns.return_value = "192.168.1.1"
                with self.assertRaises(ValueError):
                    node.sync_address()
                self.assertEqual(current.read_text(), "local 1.1.1.1")
