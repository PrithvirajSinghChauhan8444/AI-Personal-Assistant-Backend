"""Async message queue and lifecycle manager for ResearchAgent subagent swarms.

Provides:
- Per-recipient ``asyncio.Queue`` mailboxes for bidirectional Lead <-> Subagent messaging.
- Thread/async-safe tracking of subagent status, elapsed time vs. min_time, and reports.
- Clean background task spawning and shutdown for identical ResearchSubagent workers.
"""

from __future__ import annotations

import asyncio
import contextvars
import time
import uuid
from dataclasses import dataclass, field
from typing import Any, Callable, Dict, List, Optional


@dataclass
class SwarmMessage:
    """A single message routed through SwarmMessageBus."""

    msg_id: str
    swarm_id: str
    sender: str
    recipient: str
    kind: str  # "task" | "report" | "question" | "reply" | "stop"
    payload: Dict[str, Any]
    created_at: float

    def to_dict(self) -> Dict[str, Any]:
        return {
            "msg_id": self.msg_id,
            "swarm_id": self.swarm_id,
            "sender": self.sender,
            "recipient": self.recipient,
            "kind": self.kind,
            "payload": self.payload,
            "created_at": self.created_at,
        }


class SwarmMessageBus:
    """Bidirectional message queue and state store for one ResearchAgent swarm."""

    def __init__(
        self,
        swarm_id: str,
        topic: str,
        min_time_seconds: float,
        worker_ids: List[str],
        clock: Callable[[], float] = time.monotonic,
    ) -> None:
        self.swarm_id = swarm_id
        self.topic = topic
        self.min_time_seconds = max(0.0, float(min_time_seconds))
        self.worker_ids = list(worker_ids)
        self._clock = clock
        self.start_ts = self._clock()

        self._queues: Dict[str, asyncio.Queue[SwarmMessage]] = {
            "lead": asyncio.Queue(),
        }
        self.worker_status: Dict[str, str] = {}
        for wid in self.worker_ids:
            self._queues[wid] = asyncio.Queue()
            self.worker_status[wid] = "IDLE"

        self.worker_tasks: Dict[str, asyncio.Task[Any]] = {}
        self.reports: List[Dict[str, Any]] = []
        self.closed = False

    def elapsed_seconds(self) -> float:
        return max(0.0, self._clock() - self.start_ts)

    def min_time_reached(self) -> bool:
        return self.elapsed_seconds() >= self.min_time_seconds

    async def send(
        self,
        sender: str,
        recipient: str,
        kind: str,
        payload: Optional[Dict[str, Any]] = None,
    ) -> SwarmMessage:
        """Enqueues a message into the recipient's mailbox and updates state."""
        if recipient not in self._queues:
            raise ValueError(f"Unknown swarm recipient '{recipient}' in swarm '{self.swarm_id}'.")

        data = dict(payload or {})
        msg = SwarmMessage(
            msg_id=uuid.uuid4().hex[:10],
            swarm_id=self.swarm_id,
            sender=sender,
            recipient=recipient,
            kind=kind,
            payload=data,
            created_at=self._clock(),
        )

        if recipient == "lead" and kind in ("report", "question"):
            self.reports.append({
                "worker_id": sender,
                "kind": kind,
                "timestamp": msg.created_at,
                **data,
            })
            if sender in self.worker_status:
                self.worker_status[sender] = "WAITING_FOR_WORK"
        elif recipient in self.worker_status:
            if kind == "stop":
                self.worker_status[recipient] = "STOPPING"
            elif kind in ("task", "reply"):
                self.worker_status[recipient] = "RUNNING"

        await self._queues[recipient].put(msg)
        return msg

    async def poll(
        self,
        recipient: str,
        wait_seconds: float = 5.0,
        max_messages: int = 20,
    ) -> List[SwarmMessage]:
        """Waits up to wait_seconds for the first message, then drains available messages."""
        if recipient not in self._queues:
            raise ValueError(f"Unknown swarm recipient '{recipient}' in swarm '{self.swarm_id}'.")

        queue = self._queues[recipient]
        collected: List[SwarmMessage] = []

        if queue.empty() and wait_seconds > 0:
            try:
                first = await asyncio.wait_for(queue.get(), timeout=wait_seconds)
                collected.append(first)
            except asyncio.TimeoutError:
                return []

        while not queue.empty() and len(collected) < max_messages:
            try:
                collected.append(queue.get_nowait())
            except asyncio.QueueEmpty:
                break

        return collected

    async def shutdown(self, grace_seconds: float = 5.0) -> Dict[str, Any]:
        """Signals all workers to stop and awaits clean task completion."""
        self.closed = True
        for wid in self.worker_ids:
            try:
                await self.send("lead", wid, "stop", {"reason": "swarm_shutdown"})
            except Exception:
                pass

        pending = [t for t in self.worker_tasks.values() if not t.done()]
        if pending:
            done, still_running = await asyncio.wait(pending, timeout=grace_seconds)
            for task in still_running:
                task.cancel()
            if still_running:
                await asyncio.gather(*still_running, return_exceptions=True)

        for wid in self.worker_ids:
            if self.worker_status.get(wid) not in ("ERROR", "COMPLETED"):
                self.worker_status[wid] = "STOPPED"

        return {
            "swarm_id": self.swarm_id,
            "topic": self.topic,
            "elapsed_seconds": round(self.elapsed_seconds(), 2),
            "min_time_seconds": self.min_time_seconds,
            "worker_status": dict(self.worker_status),
            "total_reports": len(self.reports),
            "reports": list(self.reports),
        }


class SwarmRegistry:
    """Encapsulated runtime registry of active SwarmMessageBus instances."""

    def __init__(self) -> None:
        self._swarms: Dict[str, SwarmMessageBus] = {}

    def register(self, bus: SwarmMessageBus) -> None:
        self._swarms[bus.swarm_id] = bus

    def get(self, swarm_id: str) -> SwarmMessageBus:
        clean = (swarm_id or "").strip()
        if clean not in self._swarms:
            raise ValueError(f"Swarm '{clean}' not found. Initialize a swarm with swarm_init_agents first.")
        return self._swarms[clean]

    def remove(self, swarm_id: str) -> None:
        self._swarms.pop((swarm_id or "").strip(), None)


_DEFAULT_REGISTRY = SwarmRegistry()
_ACTIVE_REGISTRY: contextvars.ContextVar[SwarmRegistry] = contextvars.ContextVar(
    "research_swarm_registry",
    default=_DEFAULT_REGISTRY,
)
_SWARM_LAUNCHER: contextvars.ContextVar[Optional[Callable[..., Any]]] = contextvars.ContextVar(
    "research_swarm_launcher",
    default=None,
)


def set_swarm_registry(registry: SwarmRegistry) -> contextvars.Token[SwarmRegistry]:
    return _ACTIVE_REGISTRY.set(registry)


def reset_swarm_registry(token: contextvars.Token[SwarmRegistry]) -> None:
    _ACTIVE_REGISTRY.reset(token)


def register_swarm(bus: SwarmMessageBus) -> None:
    _ACTIVE_REGISTRY.get().register(bus)


def get_swarm(swarm_id: str) -> SwarmMessageBus:
    return _ACTIVE_REGISTRY.get().get(swarm_id)


def remove_swarm(swarm_id: str) -> None:
    _ACTIVE_REGISTRY.get().remove(swarm_id)


def set_swarm_launcher(launcher: Optional[Callable[..., Any]]) -> contextvars.Token[Any]:
    return _SWARM_LAUNCHER.set(launcher)


def reset_swarm_launcher(token: contextvars.Token[Any]) -> None:
    _SWARM_LAUNCHER.reset(token)


def get_swarm_launcher() -> Optional[Callable[..., Any]]:
    return _SWARM_LAUNCHER.get()
