import json
import os
import sys
from datetime import datetime, timezone, timedelta

LEVELS = ("debug", "info", "warn", "error")
threshold = os.getenv("LOG_LEVEL", "").strip().lower() or "info"


def event(level, msg, **fields):
    if LEVELS.index(level) >= LEVELS.index(threshold):
        now = datetime.now(timezone.utc)
        if os.getenv("LOG_FORMAT", "").strip().lower() == "json":
            line = json.dumps(dict(time=now.isoformat(), service="relay",
                                   level=level.upper(), msg=msg, **fields))
        else:
            stamp = now.astimezone(timezone(timedelta(hours=8))).strftime("%m-%d %H:%M:%S.%f")[:-3]
            extra = " ".join(f"{key}={value}" for key, value in fields.items())
            line = f"{stamp} | {level.upper():5} | relay | {msg} {extra}".rstrip()
        print(line, file=sys.stderr, flush=True)


if threshold not in LEVELS:
    threshold = "info"
    event("warn", "invalid LOG_LEVEL, using info")
