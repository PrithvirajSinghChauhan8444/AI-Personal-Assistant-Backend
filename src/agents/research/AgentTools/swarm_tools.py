"""Swarm lifecycle and bidirectional message-queue tools for ResearchAgent."""

from __future__ import annotations

import json
import uuid
from typing import List, Optional

from src.agents.research.AgentTools.registry import register_research_tool
from src.agents.research.swarm_bus import (
    SwarmMessageBus,
    get_swarm,
    get_swarm_launcher,
    register_swarm,
    remove_swarm,
)


@register_research_tool(
    name="swarm_init_agents",
    category="research",
    description="Initializes a parallel swarm of N identical ResearchSubagent workers with distinct initial goals and a minimum time budget.",
    risk="LOW",
    prompt_usage_tip="Call once at the start of extra_deep research to spawn parallel subagents.",
    parameters={
        "type": "object",
        "properties": {
            "topic": {"type": "string", "description": "Central research topic"},
            "num_agents": {"type": "integer", "description": "Number of identical subagents to spawn (2-6, default 3)", "default": 3},
            "min_time_minutes": {"type": "number", "description": "Minimum research duration in minutes (default 5)", "default": 5},
            "initial_goals": {
                "type": "array",
                "items": {"type": "string"},
                "description": "List of distinct initial goals, one per subagent",
            },
        },
        "required": ["topic"],
    },
    execution_domain="python_local",
    required_capability="research:swarm",
)
async def swarm_init_agents(
    topic: str,
    num_agents: int = 3,
    min_time_minutes: float = 5.0,
    initial_goals: Optional[List[str]] = None,
) -> str:
    """Initializes SwarmMessageBus and launches N identical ResearchSubagent tasks."""
    launcher = get_swarm_launcher()
    if launcher is None:
        return json.dumps({"error": "No swarm launcher bound in current ResearchAgent context."})

    count = max(2, min(6, int(num_agents)))
    min_seconds = max(1.0, float(min_time_minutes) * 60.0)
    swarm_id = f"swarm_{uuid.uuid4().hex[:8]}"
    worker_ids = [f"worker_{i}" for i in range(1, count + 1)]

    goals = [str(g).strip() for g in (initial_goals or []) if str(g).strip()]
    while len(goals) < count:
        idx = len(goals) + 1
        goals.append(f"Investigate aspect #{idx} of '{topic}' (independent primary sources & metrics)")

    bus = SwarmMessageBus(
        swarm_id=swarm_id,
        topic=topic,
        min_time_seconds=min_seconds,
        worker_ids=worker_ids,
    )
    register_swarm(bus)

    for wid, goal in zip(worker_ids, goals[:count]):
        bus.worker_status[wid] = "RUNNING"
        bus.worker_tasks[wid] = launcher(bus, wid, topic, goal)

    return json.dumps({
        "swarm_id": swarm_id,
        "topic": topic,
        "worker_ids": worker_ids,
        "assigned_goals": dict(zip(worker_ids, goals[:count])),
        "min_time_seconds": min_seconds,
        "status": "RUNNING",
    })


@register_research_tool(
    name="swarm_send_task",
    category="research",
    description="Sends a new research goal, follow-up task, or reply to a specific subagent in the swarm.",
    risk="LOW",
    prompt_usage_tip="Use after polling reports to assign new work or answer a subagent question.",
    parameters={
        "type": "object",
        "properties": {
            "swarm_id": {"type": "string", "description": "Active swarm ID returned by swarm_init_agents"},
            "worker_id": {"type": "string", "description": "Target subagent ID (e.g. 'worker_1')"},
            "goal": {"type": "string", "description": "New research goal or answer to send to the subagent"},
            "instructions": {"type": "string", "description": "Optional additional guidance or constraints", "default": ""},
            "kind": {"type": "string", "enum": ["task", "reply"], "description": "Message kind (default: task)", "default": "task"},
        },
        "required": ["swarm_id", "worker_id", "goal"],
    },
    execution_domain="python_local",
    required_capability="research:swarm",
)
async def swarm_send_task(
    swarm_id: str,
    worker_id: str,
    goal: str,
    instructions: str = "",
    kind: str = "task",
) -> str:
    """Enqueues a task or reply for a specific subagent."""
    bus = get_swarm(swarm_id)
    msg = await bus.send(
        sender="lead",
        recipient=worker_id.strip(),
        kind=kind if kind in ("task", "reply") else "task",
        payload={"goal": goal, "instructions": instructions},
    )
    return json.dumps({
        "delivered": True,
        "msg_id": msg.msg_id,
        "worker_id": worker_id,
        "elapsed_seconds": round(bus.elapsed_seconds(), 2),
        "min_time_reached": bus.min_time_reached(),
    })


@register_research_tool(
    name="swarm_poll_reports",
    category="research",
    description="Polls the Lead message queue for incoming subagent reports/questions and checks elapsed time vs. min_time.",
    risk="LOW",
    prompt_usage_tip="Call repeatedly in extra_deep mode to collect subagent updates and decide next assignments.",
    parameters={
        "type": "object",
        "properties": {
            "swarm_id": {"type": "string", "description": "Active swarm ID"},
            "wait_seconds": {"type": "number", "description": "Max seconds to wait for new reports (default 10)", "default": 10.0},
        },
        "required": ["swarm_id"],
    },
    execution_domain="python_local",
    required_capability="research:swarm",
)
async def swarm_poll_reports(swarm_id: str, wait_seconds: float = 10.0) -> str:
    """Polls incoming reports and questions from subagents."""
    bus = get_swarm(swarm_id)
    msgs = await bus.poll("lead", wait_seconds=max(0.0, float(wait_seconds)))
    return json.dumps({
        "swarm_id": swarm_id,
        "elapsed_seconds": round(bus.elapsed_seconds(), 2),
        "min_time_seconds": bus.min_time_seconds,
        "min_time_reached": bus.min_time_reached(),
        "worker_status": dict(bus.worker_status),
        "messages": [m.to_dict() for m in msgs],
        "total_reports_collected": len(bus.reports),
    })


@register_research_tool(
    name="swarm_shutdown",
    category="research",
    description="Signals all swarm subagents to stop, awaits clean exit, and returns all collected reports.",
    risk="LOW",
    prompt_usage_tip="Call once min_time_reached is true and you are ready to synthesize the final report.",
    parameters={
        "type": "object",
        "properties": {
            "swarm_id": {"type": "string", "description": "Active swarm ID"},
        },
        "required": ["swarm_id"],
    },
    execution_domain="python_local",
    required_capability="research:swarm",
)
async def swarm_shutdown(swarm_id: str) -> str:
    """Stops all subagents and returns consolidated swarm reports."""
    bus = get_swarm(swarm_id)
    summary = await bus.shutdown()
    remove_swarm(swarm_id)
    return json.dumps(summary)


@register_research_tool(
    name="swarm_report_to_lead",
    category="research",
    description="Sends a research report or guidance request from a subagent back to the Lead ResearchAgent.",
    risk="LOW",
    prompt_usage_tip="Subagents call this to report findings or ask the Lead ResearchAgent for clarification.",
    parameters={
        "type": "object",
        "properties": {
            "swarm_id": {"type": "string", "description": "Active swarm ID"},
            "worker_id": {"type": "string", "description": "Your subagent worker ID"},
            "summary": {"type": "string", "description": "Detailed findings or question for Lead ResearchAgent"},
            "sources": {"type": "array", "items": {"type": "string"}, "description": "Verified source URLs"},
            "open_leads": {"type": "array", "items": {"type": "string"}, "description": "Remaining questions or leads"},
            "needs_guidance": {"type": "boolean", "description": "True if asking Lead a question rather than submitting final findings", "default": False},
        },
        "required": ["swarm_id", "worker_id", "summary"],
    },
    execution_domain="python_local",
    required_capability="research:swarm",
)
async def swarm_report_to_lead(
    swarm_id: str,
    worker_id: str,
    summary: str,
    sources: Optional[List[str]] = None,
    open_leads: Optional[List[str]] = None,
    needs_guidance: bool = False,
) -> str:
    """Subagent tool to send findings or questions to the Lead ResearchAgent."""
    bus = get_swarm(swarm_id)
    kind = "question" if needs_guidance else "report"
    msg = await bus.send(
        sender=worker_id.strip(),
        recipient="lead",
        kind=kind,
        payload={
            "summary": summary,
            "sources": list(sources or []),
            "open_leads": list(open_leads or []),
        },
    )
    return json.dumps({"sent": True, "msg_id": msg.msg_id, "kind": kind})


@register_research_tool(
    name="swarm_poll_assignment",
    category="research",
    description="Polls a subagent's mailbox for the next goal assignment, reply, or stop signal from Lead ResearchAgent.",
    risk="LOW",
    prompt_usage_tip="Subagents call this after reporting to receive their next task or stop signal.",
    parameters={
        "type": "object",
        "properties": {
            "swarm_id": {"type": "string", "description": "Active swarm ID"},
            "worker_id": {"type": "string", "description": "Your subagent worker ID"},
            "wait_seconds": {"type": "number", "description": "Max seconds to wait for next assignment (default 30)", "default": 30.0},
        },
        "required": ["swarm_id", "worker_id"],
    },
    execution_domain="python_local",
    required_capability="research:swarm",
)
async def swarm_poll_assignment(
    swarm_id: str,
    worker_id: str,
    wait_seconds: float = 30.0,
) -> str:
    """Subagent tool to receive the next task or stop signal from Lead."""
    bus = get_swarm(swarm_id)
    msgs = await bus.poll(worker_id.strip(), wait_seconds=max(0.0, float(wait_seconds)))
    return json.dumps({
        "swarm_id": swarm_id,
        "worker_id": worker_id,
        "messages": [m.to_dict() for m in msgs],
    })
