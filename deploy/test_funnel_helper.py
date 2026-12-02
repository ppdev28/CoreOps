"""Exercise the Funnel helper without publishing anything on the host."""
import copy
import importlib.machinery
import importlib.util
import io
from pathlib import Path
import unittest
from unittest.mock import Mock, patch

loader = importlib.machinery.SourceFileLoader(
    "restricted_funnel", str(Path(__file__).with_name("coreops-funnel")))
spec = importlib.util.spec_from_loader(loader.name, loader)
helper = importlib.util.module_from_spec(spec)
loader.exec_module(helper)

REVISION = "a" * 64
HOST = "node.example.ts.net"


class FunnelHelperTest(unittest.TestCase):
    def setUp(self):
        self.status = {
            "BackendState": "Running",
            "Self": {"DNSName": HOST + ".", "CapMap": {
                "https": None, "funnel": None,
                "https://tailscale.com/cap/funnel-ports?ports=443,8443,10000": None,
            }},
        }
        self.prefs = {"ShieldsUp": False}
        self.config = {
            "TCP": {"443": {"HTTPS": True}},
            "Web": {f"{HOST}:443": {"Handlers": {"/": {"Proxy": "http://127.0.0.1:8000"}}}},
            "Foreground": {
                "existing": {"TCP": {"8443": {"HTTPS": True}}},
            },
        }
        self.requests = []

    def call(self, method, endpoint, payload=None, etag=None):
        self.requests.append((method, endpoint, payload, etag))
        if method == "POST":
            self.assertEqual(endpoint, "serve-config")
            self.assertEqual(etag, REVISION)
            return None, None
        return {
            "status?peers=false": (self.status, None),
            "prefs": (self.prefs, None),
            "serve-config": (copy.deepcopy(self.config), REVISION),
        }[endpoint]

    def test_check_is_read_only_and_selects_free_port(self):
        with patch.object(helper, "call", self.call):
            self.assertEqual(helper.candidate()[:2], (HOST, "10000"))
        self.assertTrue(all(call[0] == "GET" for call in self.requests))

    def test_only_ephemeral_exact_socket_is_added_under_revision_guard(self):
        connection = Mock()
        connection.getresponse.return_value = Mock(
            status=200, readline=io.BytesIO(b'{"SessionID":"ours"}\n').readline)
        with patch.object(helper, "call", self.call):
            self.assertEqual(helper.publish(connection), f"https://{HOST}:10000")
        connection.request.assert_called_once_with("GET", "/localapi/v0/watch-ipn-bus?mask=2")
        connection.close.assert_not_called()
        config = self.requests[-1][2]
        self.assertEqual(config["Foreground"].pop("ours"), {
            "TCP": {"10000": {"HTTPS": True}},
            "Web": {f"{HOST}:10000": {"Handlers": {"/": {"Proxy": "unix:" + helper.DOWNLOAD}}}},
            "AllowFunnel": {f"{HOST}:10000": True},
        })
        self.assertEqual(config, self.config)

    def test_fails_closed_when_shields_up_or_all_ports_occupied(self):
        with patch.object(helper, "call", self.call):
            self.prefs["ShieldsUp"] = True
            with self.assertRaisesRegex(helper.Unavailable, "Shields Up"):
                helper.candidate()
            self.prefs["ShieldsUp"] = False
            self.config["TCP"]["10000"] = {"TCPForward": "127.0.0.1:9999"}
            with self.assertRaisesRegex(helper.Unavailable, "No permitted Funnel port"):
                helper.candidate()
            self.status["Self"]["CapMap"].pop("funnel")
            with self.assertRaisesRegex(helper.Unavailable, "Funnel attribute"):
                helper.candidate()
        self.assertTrue(all(call[0] == "GET" for call in self.requests))

    def test_missing_session_id_never_writes_serve_configuration(self):
        connection = Mock()
        connection.getresponse.return_value = Mock(status=200, readline=lambda _: b"{}\n")
        with patch.object(helper, "call", self.call), self.assertRaises(helper.Unavailable):
            helper.publish(connection)
        self.assertEqual(self.requests, [])
