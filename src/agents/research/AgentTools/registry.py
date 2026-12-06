"""Shared tool registry and decorator for ResearchAgent tools."""

from __future__ import annotations

from typing import Any, Callable, Dict, Optional, Tuple

from src.agents.contracts import ToolDefinition

# Registry mapping: tool_name -> (ToolDefinition, Optional[Callable])
RESEARCH_TOOLS_REGISTRY: Dict[str, Tuple[ToolDefinition, Optional[Callable[..., Any]]]] = {}


def register_research_tool(
    name: str,
    category: str,
    description: str,
    risk: str = "LOW",
    prompt_usage_tip: str = "",
    parameters: Optional[Dict[str, Any]] = None,
    execution_domain: str = "python_local",
    required_capability: str = "",
) -> Callable[[Optional[Callable[..., Any]]], Optional[Callable[..., Any]]]:
    """Decorator to declare and register a research tool."""

    def decorator(fn: Optional[Callable[..., Any]] = None) -> Optional[Callable[..., Any]]:
        tool_def = ToolDefinition(
            name=name,
            category=category,
            description=description,
            risk=risk,
            prompt_usage_tip=prompt_usage_tip,
            parameters=parameters or {"type": "object", "properties": {}},
            execution_domain=execution_domain,
            required_capability=required_capability,
        )
        RESEARCH_TOOLS_REGISTRY[name] = (tool_def, fn)
        return fn

    return decorator
