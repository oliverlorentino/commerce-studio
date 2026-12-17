"""Finite design model, not application code. Run with Python 3.10+.

One non-idempotent paid operation, one candidate, one change of baseline.
Each edge is atomic. 'received' represents external truth hidden from the
coordinator. Only verified receipt events can disclose that truth.
"""
from collections import deque
from dataclasses import dataclass, replace


@dataclass(frozen=True)
class State:
    phase: str = "new"
    reservations: int = 0
    received: int = 0
    settlements: int = 0
    cancelled: bool = False
    stale: bool = False
    adopted: bool = False


def edges(s: State, unsafe_retry: bool):
    active = not (s.cancelled or s.stale)
    if not s.adopted:
        if not s.cancelled:
            yield "cancel", replace(s, cancelled=True)
        if not s.stale:
            yield "change input", replace(s, stale=True)
    if s.phase == "new" and active:
        yield "reserve", replace(s, phase="reserved", reservations=1)
    if s.phase == "reserved":
        if active:
            yield "claim dispatch", replace(s, phase="dispatching")
        else:
            yield "release", replace(s, phase="closed", reservations=0)
    if s.phase == "dispatching":
        # Even after local cancellation, an already in-flight request can land.
        yield "lost before receipt", replace(s, phase="unknown")
        for target in ("unknown", "accepted"):
            yield "provider received / " + target, replace(
                s, phase=target, received=s.received + 1
            )
    if s.phase == "unknown":
        if unsafe_retry and active:
            yield "retry on timeout", replace(s, phase="dispatching")
        # These edges model authoritative provider replies, never a guess.
        if s.received:
            yield "verified receipt", replace(s, phase="accepted")
        else:
            yield "verified non-acceptance", replace(s, phase="reserved")
    if s.phase == "accepted":
        yield "result + settle", replace(
            s, phase="ready", settlements=s.settlements + 1, reservations=0
        )
    if s.phase == "ready" and active and not s.adopted:
        yield "adopt", replace(s, adopted=True)


def check(unsafe_retry=False):
    queue = deque([(State(), ())])
    seen = {State()}
    transitions = 0
    while queue:
        s, trace = queue.popleft()
        if not (
            s.received <= 1
            and s.settlements <= s.received
            and s.reservations + s.settlements <= 1
            and (s.phase != "unknown" or s.reservations == 1)
            and (not s.adopted or (
                s.phase == "ready" and not s.stale and not s.cancelled
                and s.settlements == 1
            ))
        ):
            return len(seen), transitions, trace
        for action, target in edges(s, unsafe_retry):
            transitions += 1
            if target not in seen:
                seen.add(target)
                queue.append((target, trace + (action,)))
    if not any(s.adopted for s in seen):
        raise AssertionError("no successful path")
    if not any(s.cancelled and s.settlements for s in seen):
        raise AssertionError("late result path not covered")
    return len(seen), transitions, ()


if __name__ == "__main__":
    count, transitions, failure = check()
    if failure:
        raise AssertionError(failure)
    print(f"Safe model: {count} reachable states, {transitions} transitions")
    _, _, counterexample = check(unsafe_retry=True)
    if not counterexample:
        raise AssertionError("negative control did not fail")
    print("Unsafe control:", " -> ".join(counterexample))
