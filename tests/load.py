"""A bounded small-file workload on a disposable, loopback-only sandbox."""

from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
from pathlib import Path
import secrets
import sys
import time

from flows import Browser, batch, chunk, create, digest, options


def many(profile):
    config = json.loads((profile / "config.local.json").read_text())
    assert config["mode"] == "sandbox" and Path(config["sandboxDir"]) == profile / "sandbox"
    person = Browser(config["panelURL"])
    guest = Browser(config["publicURL"])
    user = person.sign_in(profile, "admin")
    size = 1000
    link = create(person, user, "request", options(user, "Arxiu fotogràfic", maxFiles=size))
    guest.visit(link)
    base = "/api/l/" + link["id"]
    metrics = "/api/admin/metrics"
    before = person.call(metrics)
    assert before["reserved"] == 0 and before["free"] - before["floor"] > 96 * 2**20
    # Deliberately reuse leaf names under separate relative paths.
    seed = secrets.token_bytes(32)
    data = {
        f"Lot {i // 100:02d}/Foto {i % 100:03d}.bin": hashlib.shake_256(
            seed + i.to_bytes(4, "big")
        ).digest(1024)
        for i in range(size)
    }
    started = time.monotonic()
    files = batch(guest, base, data)
    assert len(files) == size
    first = next(iter(files.values()))
    dest = profile / "sandbox" / "Studio" / "Bústia" / ("ST-" + first["batch"])
    chunk(guest, base, first, 0, data[first["name"]])
    for _ in range(120):
        current = guest.call(base + "/files")["files"]
        if sum(f["state"] == "saved" for f in current) == 1:
            break
        time.sleep(0.1)
    else:
        raise AssertionError("no early receipt")
    first_receipt = next(f["receipt"] for f in current if f["state"] == "saved")
    assert first_receipt and (dest / first["name"]).read_bytes() == data[first["name"]]
    early = time.monotonic() - started
    peak = 0

    def send(row):
        chunk(guest, base, row, 0, data[row["name"]])

    with ThreadPoolExecutor(max_workers=3) as pool:
        for i, _ in enumerate(pool.map(send, list(files.values())[1:])):
            if i % 100 == 0:
                stats = person.call(metrics)
                peak = max(peak, stats["reserved"])
                assert stats["free"] > stats["floor"]
    for _ in range(300):
        remaining = person.call(metrics)
        peak = max(peak, remaining["reserved"])
        if remaining["files"] == 0:
            break
        time.sleep(0.2)
    result = guest.call(base + "/files")["files"]
    elapsed = time.monotonic() - started
    assert remaining["reserved"] == 0 and remaining["queue"] == 0
    assert len(result) == len(data) == len({f["receipt"] for f in result})
    assert len([p for p in dest.rglob("*") if p.is_file()]) == size
    assert first_receipt == next(f["receipt"] for f in result if f["id"] == first["id"])
    for f in result:
        original = data[f["name"]]
        assert f["state"] == "saved" and f["receipt"] and digest(original) == f["digest"]
        assert original == (dest / f["name"]).read_bytes()
    print(
        f"OK {size} files, {size * 1024} bytes, first receipt {early:.3f}s, "
        f"last receipt {elapsed:.3f}s, peak sampled reservation {peak} bytes, spool empty"
    )


if __name__ == "__main__":
    many(Path(sys.argv[1]).resolve())
