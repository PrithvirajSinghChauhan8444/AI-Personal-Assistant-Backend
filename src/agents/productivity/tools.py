"""Tool definitions for ProductivityAgent."""

from typing import List

from src.agents.contracts import ToolDefinition
from src.memory.tools.tool_definitions import CONSULT_MEMORY_TOOL

PRODUCTIVITY_TOOLS: List[ToolDefinition] = [
    # Authentication & Account Tools
    ToolDefinition(
        name="google_auth_login",
        category="workspace",
        description="Checks whether the Google Workspace account is already verified and, if not (or if force_verify is true), initiates the OAuth flow and prints the direct authorization link.",
        risk="LOW",
        prompt_usage_tip="Call this when Google credentials/tokens are missing or expired, or when the user asks to log in / connect their Google account. Checks if the account is already verified first unless force_verify=true.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "port": {"type": "integer", "description": "Local callback port (default: 9915)", "default": 9915},
                "force_verify": {"type": "boolean", "description": "If true, bypasses the existing-account verification check and forces a fresh OAuth login flow (default: false)", "default": False},
            },
        },
    ),

    # Gmail Tools
    ToolDefinition(
        name="gmail_list",
        category="workspace",
        description="Lists recent emails matching query via Google Workspace OAuth client.",
        risk="LOW",
        prompt_usage_tip="Use to check incoming mail, search for notifications, or locate message IDs for gmail_read.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "query": {"type": "string", "description": "Gmail query (e.g. 'is:unread', default: 'in:inbox')", "default": "in:inbox"},
                "limit": {"type": "integer", "description": "Maximum emails to retrieve (default: 10)", "default": 10},
            },
        },
    ),
    ToolDefinition(
        name="gmail_read",
        category="workspace",
        description="Reads full email headers and decoded body content for a specific message ID.",
        risk="LOW",
        prompt_usage_tip="Use after obtaining message IDs from gmail_list to review full email conversations.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "message_id": {"type": "string", "description": "Gmail message ID returned from gmail_list"},
            },
            "required": ["message_id"],
        },
    ),
    ToolDefinition(
        name="gmail_check_unread",
        category="workspace",
        description="Fetches count and headers of unread emails across inbox.",
        risk="LOW",
        prompt_usage_tip="Use during briefings or status checks to triage incoming emails quickly.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "limit": {"type": "integer", "description": "Maximum unread emails to retrieve (default: 5)", "default": 5},
            },
        },
    ),
    ToolDefinition(
        name="gmail_send_draft",
        category="workspace",
        description="Creates a new email draft in Gmail without sending it immediately.",
        risk="MEDIUM",
        prompt_usage_tip="Use to prepare email communications. Drafts allow user review before dispatch.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "to": {"type": "string", "description": "Recipient email address"},
                "subject": {"type": "string", "description": "Email subject line"},
                "body": {"type": "string", "description": "Email message body"},
            },
            "required": ["to", "subject", "body"],
        },
    ),
    ToolDefinition(
        name="gmail_reply",
        category="workspace",
        description="Replies directly to an existing email thread, preserving conversation headers and thread ID.",
        risk="MEDIUM",
        prompt_usage_tip="Use to reply to a specific email thread. Prefer drafting first unless direct reply is explicitly instructed.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "message_id": {"type": "string", "description": "Original Gmail message ID to reply to"},
                "body": {"type": "string", "description": "Reply email body content"},
            },
            "required": ["message_id", "body"],
        },
    ),
    ToolDefinition(
        name="gmail_send",
        category="workspace",
        description="Dispatches an email directly to a recipient. High risk operation.",
        risk="HIGH",
        prompt_usage_tip="Use only when the user explicitly instructs immediate email sending without a draft.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "to": {"type": "string", "description": "Recipient email address"},
                "subject": {"type": "string", "description": "Email subject line"},
                "body": {"type": "string", "description": "Email body content"},
            },
            "required": ["to", "subject", "body"],
        },
    ),

    # Calendar Tools
    ToolDefinition(
        name="calendar_list",
        category="workspace",
        description="Lists scheduled Google Calendar events within a specified time window.",
        risk="LOW",
        prompt_usage_tip="Use to check schedules, meetings, and upcoming deadlines.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "time_min": {"type": "string", "description": "RFC3339 timestamp start filter (default: start of today)"},
                "time_max": {"type": "string", "description": "RFC3339 timestamp end filter (default: 7 days ahead)"},
                "limit": {"type": "integer", "description": "Maximum events to return (default: 10)", "default": 10},
            },
        },
    ),
    ToolDefinition(
        name="calendar_create_event",
        category="workspace",
        description="Creates a new event on Google Calendar with start time, duration, and notes.",
        risk="MEDIUM",
        prompt_usage_tip="Use to schedule meetings, appointments, or deadlines. Verify conflicts with calendar_list first.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "summary": {"type": "string", "description": "Title or summary of the event"},
                "start_time": {"type": "string", "description": "ISO/RFC3339 start timestamp (e.g. '2026-11-14T10:00:00Z')"},
                "duration_hours": {"type": "number", "description": "Duration in hours (default: 1.0)", "default": 1.0},
                "description": {"type": "string", "description": "Optional notes or meeting agenda"},
                "color": {"type": "string", "description": "Optional color name (blue, green, orange, red, purple)"},
            },
            "required": ["summary", "start_time"],
        },
    ),
    ToolDefinition(
        name="calendar_edit_event",
        category="workspace",
        description="Edits an existing event on Google Calendar by event ID.",
        risk="MEDIUM",
        prompt_usage_tip="Use to reschedule or modify meeting title, time, or description.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "event_id": {"type": "string", "description": "Google Calendar event ID to modify"},
                "summary": {"type": "string", "description": "Updated event summary/title"},
                "start_time": {"type": "string", "description": "Updated start timestamp"},
                "duration_hours": {"type": "number", "description": "Updated duration in hours"},
                "description": {"type": "string", "description": "Updated notes or agenda"},
                "color": {"type": "string", "description": "Updated color name"},
            },
            "required": ["event_id"],
        },
    ),
    ToolDefinition(
        name="calendar_delete_event",
        category="workspace",
        description="Permanently deletes an event from Google Calendar by event ID.",
        risk="HIGH",
        prompt_usage_tip="Use when meetings or calendar reminders are cancelled.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "event_id": {"type": "string", "description": "Google Calendar event ID to delete"},
            },
            "required": ["event_id"],
        },
    ),

    # Google Tasks Tools
    ToolDefinition(
        name="tasks_list",
        category="workspace",
        description="Lists pending items from the user's Google Tasks.",
        risk="LOW",
        prompt_usage_tip="Use to inspect pending to-do items and reminders.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "task_list_id": {"type": "string", "description": "Optional task list ID (defaults to '@default')"},
                "limit": {"type": "integer", "description": "Maximum tasks to return (default: 10)", "default": 10},
            },
        },
    ),
    ToolDefinition(
        name="tasks_create",
        category="workspace",
        description="Creates a new to-do task item in Google Tasks.",
        risk="MEDIUM",
        prompt_usage_tip="Use to record action items, reminders, and homework assignments.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "task_list_id": {"type": "string", "description": "Optional task list ID (defaults to '@default')"},
                "title": {"type": "string", "description": "Title of the task to add"},
                "notes": {"type": "string", "description": "Optional notes or details"},
                "due": {"type": "string", "description": "Optional RFC3339 due timestamp"},
            },
            "required": ["title"],
        },
    ),

    # Google Classroom Tools
    ToolDefinition(
        name="classroom_list_courses",
        category="workspace",
        description="Lists active Google Classroom courses that the user is enrolled in or teaching.",
        risk="LOW",
        prompt_usage_tip="Use to discover course IDs and names for coursework lookups.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "limit": {"type": "integer", "description": "Maximum courses to retrieve (default: 20)", "default": 20},
            },
        },
    ),
    ToolDefinition(
        name="classroom_list_assignments",
        category="workspace",
        description="Lists coursework assignments, due dates, and point values for a specified Google Classroom course.",
        risk="LOW",
        prompt_usage_tip="Use to inspect upcoming homework, projects, and due dates for a course.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "course_id": {"type": "string", "description": "Google Classroom course ID"},
                "limit": {"type": "integer", "description": "Maximum assignments to return (default: 20)", "default": 20},
            },
            "required": ["course_id"],
        },
    ),
    ToolDefinition(
        name="classroom_get_assignment",
        category="workspace",
        description="Retrieves complete details, description, due date, and points for a specific Google Classroom assignment.",
        risk="LOW",
        prompt_usage_tip="Use after obtaining assignment IDs from classroom_list_assignments to inspect complete instructions.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "course_id": {"type": "string", "description": "Google Classroom course ID"},
                "assignment_id": {"type": "string", "description": "Coursework assignment ID"},
            },
            "required": ["course_id", "assignment_id"],
        },
    ),
    ToolDefinition(
        name="classroom_list_announcements",
        category="workspace",
        description="Lists teacher announcements, stream notices, and updates for a Google Classroom course.",
        risk="LOW",
        prompt_usage_tip="Use to check instructor announcements, notices, and stream updates.",
        parameters={
            "type": "object",
            "properties": {
                "account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com'). Choose the matching email from the connected accounts in the user profile context."},
                "course_id": {"type": "string", "description": "Google Classroom course ID"},
                "limit": {"type": "integer", "description": "Maximum announcements to retrieve (default: 20)", "default": 20},
            },
            "required": ["course_id"],
        },
    ),

    # System Time
    ToolDefinition(
        name="sys_get_time",
        category="system",
        description="Returns the current system timestamp in both local time and UTC.",
        risk="LOW",
        prompt_usage_tip="Use to verify today's date, day of week, or current time before scheduling events.",
        parameters={
            "type": "object",
            "properties": {},
        },
    ),
    # Visual Diagrams & Mindmaps (Excalidraw MCP)
    ToolDefinition(
        name="excalidraw__create_diagram",
        category="mcp",
        description="Generates an Excalidraw architecture diagram or mindmap with nodes and edges and saves it to workspace/artifacts/.",
        risk="LOW",
        prompt_usage_tip="Use when user asks to visually map, chart, or diagram a system, concept, or workflow.",
        parameters={
            "type": "object",
            "properties": {
                "name": {"type": "string", "description": "Filename without extension (e.g. system_architecture)"},
                "title": {"type": "string", "description": "Diagram title header"},
                "nodes": {
                    "type": "array",
                    "items": {
                        "type": "object",
                        "properties": {
                            "id": {"type": "string"},
                            "label": {"type": "string"},
                            "type": {"type": "string", "enum": ["rectangle", "ellipse", "diamond"], "default": "rectangle"},
                            "color": {"type": "string", "enum": ["blue", "green", "orange", "red", "purple", "yellow", "gray"], "default": "blue"},
                        },
                        "required": ["id", "label"],
                    },
                    "description": "List of node boxes/shapes to place on canvas",
                },
                "edges": {
                    "type": "array",
                    "items": {
                        "type": "object",
                        "properties": {
                            "from_id": {"type": "string"},
                            "to_id": {"type": "string"},
                            "label": {"type": "string"},
                        },
                        "required": ["from_id", "to_id"],
                    },
                    "description": "Directed arrows connecting from_id to to_id",
                },
            },
            "required": ["name", "nodes"],
        },
    ),
    ToolDefinition(
        name="excalidraw__create_flowchart",
        category="mcp",
        description="Creates a top-down visual flowchart from sequential steps (start, step, decision, end).",
        risk="LOW",
        prompt_usage_tip="Use to generate visual flowcharts of algorithms, decision flows, or business processes.",
        parameters={
            "type": "object",
            "properties": {
                "name": {"type": "string", "description": "Filename without extension (e.g. login_flow)"},
                "title": {"type": "string", "description": "Flowchart title header"},
                "steps": {
                    "type": "array",
                    "items": {
                        "type": "object",
                        "properties": {
                            "id": {"type": "string"},
                            "text": {"type": "string"},
                            "type": {"type": "string", "enum": ["start", "step", "decision", "end"], "default": "step"},
                        },
                        "required": ["id", "text"],
                    },
                    "description": "Sequential steps of the process",
                },
            },
            "required": ["name", "steps"],
        },
    ),
    ToolDefinition(
        name="excalidraw__list_diagrams",
        category="mcp",
        description="Lists all saved Excalidraw diagram files in workspace/artifacts/.",
        risk="LOW",
        prompt_usage_tip="Use to check existing diagram files or verify file creation.",
        parameters={"type": "object", "properties": {}},
    ),
    CONSULT_MEMORY_TOOL,
]
