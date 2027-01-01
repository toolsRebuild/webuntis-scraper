"""The Untis Mobile key: log in without the password.

WebUntis shows it under profile -> "Data access" -> "Access via Untis
Mobile" ("Freigaben" -> "Zugriff über Untis Mobile"), as a QR code with an
untis://setschool link. The app derives one-time codes (TOTP) from it.
"""
from __future__ import annotations

import base64
import binascii
import hashlib
import hmac
import struct
from urllib.parse import parse_qs


def _decode(key: str) -> bytes:
    key = "".join(key.split()).replace("-", "").upper().rstrip("=")
    try:
        secret = base64.b32decode(key + "=" * (-len(key) % 8))
    except (binascii.Error, ValueError):
        secret = b""
    if not secret:
        # Never include the key itself: this ends up in logs and terminals.
        raise ValueError("not a valid Untis Mobile key (expected letters A-Z and digits 2-7)")
    return secret


def one_time_code(key: str, now: float) -> str:
    """RFC 6238 code for the Unix time `now` (SHA-1, 30 seconds, 6 digits)."""
    digest = hmac.new(_decode(key), struct.pack(">Q", int(now) // 30), hashlib.sha1).digest()
    offset = digest[-1] & 0x0F
    number = struct.unpack(">I", digest[offset:offset + 4])[0] & 0x7FFFFFFF
    return f"{number % 1_000_000:06d}"


def parse(text: str) -> tuple[str, str | None]:
    """(key, username) from the key itself or from the QR code's
    untis:// link; the username is None for a plain key."""
    text = text.strip()
    username = None
    if text.lower().startswith("untis://"):
        query = parse_qs(text.partition("#")[0].partition("?")[2])
        text = query.get("key", [""])[0]
        username = query.get("user", [None])[0]
    _decode(text)
    return text, username
