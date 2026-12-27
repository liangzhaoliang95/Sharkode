"""Create the initial Cloud console owner in PULSE_STATE. Run as the Cloud user."""
import base64
import getpass
import hashlib
import json
import os
from pathlib import Path
import secrets
import sys

def create(directory, name, password):
    if not name.strip() or len(password.encode()) < 12:
        raise ValueError("请填写管理员名和至少 12 字节的独立密码")
    salt = secrets.token_bytes(16)
    digest = hashlib.pbkdf2_hmac("sha256", password.encode(), salt, 600000, 32)
    payload = dict(Username=name, Salt=base64.b64encode(salt).decode(),
                   Hash=base64.b64encode(digest).decode())
    path = directory / "console-auth.json"
    with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "w") as f:
        json.dump(payload, f)
    print("已创建", path)

if __name__ == "__main__":
    if len(sys.argv) != 2 or not sys.stdin.isatty():
        sys.exit("请在交互终端执行 init-admin.py 管理员名")
    secret = getpass.getpass("管理密码：")
    if secret != getpass.getpass("再次输入："):
        sys.exit("两次输入不一致")
    create(Path(os.environ["PULSE_STATE"]), sys.argv[1], secret)
