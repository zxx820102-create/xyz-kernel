"""Offline Accept replay for Unix CI. Workers emit fixed-size scheduling records only."""
import os
import struct
import subprocess
import sys
import time


def clock(lane, start):
    # Absolute deadlines, independent of server completions.
    probes = lane == 3
    for i in range(40 if probes else 25000):
        offset = 3_250_000_000 + i * 500_000_000 if probes else (3*i + lane)*1_000_000//3
        due = start + offset
        time.sleep(max(0, due - time.time_ns()) / 1e9)
        os.write(1, struct.pack("<QB", due, probes))


def replay(binary, cap):
    print(f"replay {binary} cap={cap}", flush=True)
    with subprocess.Popen(
        [binary, "-test.run=^TestAcceptReplay$", "-test.v", "-test.timeout=55s"],
        env=dict(os.environ, ACCEPT_CAP=cap), stdin=subprocess.PIPE
    ) as test:
        start = time.time_ns() + 1_000_000_000
        workers = [subprocess.Popen(
            [sys.executable, __file__, str(lane), str(start)], stdout=test.stdin
        ) for lane in range(4)]
        test.stdin.close()
        codes = [w.wait() for w in workers]
        return test.wait() == 0 and not any(codes)


if __name__ == "__main__":
    if len(sys.argv) == 3:
        clock(int(sys.argv[1]), int(sys.argv[2]))
    else:
        results = [replay(binary, cap) for binary, cap in
                   [("bin/accept-base", "0"), ("bin/accept-new", "1024"),
                    ("bin/accept-new", "4096")]]
        sys.exit(0 if all(results) else 1)
