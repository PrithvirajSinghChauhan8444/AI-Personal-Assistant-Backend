"""Standalone executable CLI entrypoint for CuriosityAgent."""

from __future__ import annotations

import argparse
import asyncio
import sys

from dotenv import load_dotenv

from src.agents.curiosity.agent import CuriosityAgent
from src.agents.factory import load_agents_config
from src.models.factory import ModelFactory

load_dotenv("config/.env")
load_dotenv(".env")


def main() -> None:
    parser = argparse.ArgumentParser(description="Standalone Curiosity & System Audit Agent")
    parser.add_argument(
        "prompt",
        nargs="*",
        help="Optional curiosity/audit prompt (defaults to full system audit & calibration)",
    )
    parser.add_argument("--model", type=str, default=None, help="Optional model override")
    parser.add_argument("--quiet", action="store_true", help="Suppress tool/thought trace output")
    args = parser.parse_args()

    prompt_text = " ".join(args.prompt).strip()
    if not prompt_text:
        prompt_text = (
            "Run Curiosity Mode: perform a full read-only audit of my system, hardware, "
            "desktop stack, directories, apps, and keybindings; save everything to the Memory Vault; "
            "give me tailored workflow suggestions; and ask concise questions for any personality, "
            "requirement, or expectation gaps."
        )

    agents_cfg = load_agents_config()
    curiosity_cfg = agents_cfg.get("curiosity", {})
    model_id = args.model or curiosity_cfg.get("model_override") or "google:gemini-3.5-flash"

    client = ModelFactory.get_client(model_id=model_id, temperature=0.2)
    agent = CuriosityAgent(model_client=client)
    result = asyncio.run(agent.run_standalone(prompt=prompt_text, verbose=not args.quiet))
    if result.status != "success":
        sys.exit(1)


if __name__ == "__main__":
    main()
