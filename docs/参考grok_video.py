#!/usr/bin/env python3
"""Submit, poll, and download Grok Imagine video tasks."""

from __future__ import annotations

import argparse
import base64
import getpass
import json
import mimetypes
import os
from pathlib import Path
import platform
import re
import subprocess
import sys
import time
from typing import Any
from urllib.error import HTTPError, URLError
from urllib.parse import quote
from urllib.request import Request, urlopen

API_KEY_ENV = "AILILI_GROK_VIDEO_API_KEY"
DEFAULT_BASE_URL = "https://image.lingjue.chat/v1"
DEFAULT_MODEL = "grok-imagine-video"
ALLOWED_RESOLUTIONS = ("480p", "720p", "1080p")
ALLOWED_ASPECT_RATIOS = ("16:9", "9:16", "1:1", "4:3", "3:4", "2:3", "3:2")
SUCCESS_STATES = {"completed", "complete", "succeeded", "success", "done"}
FAILURE_STATES = {"failed", "failure", "error", "cancelled", "canceled", "expired"}


class VideoError(RuntimeError):
    pass


def request(api_key: str, method: str, url: str, payload: dict[str, Any] | None = None) -> tuple[bytes, str]:
    data = json.dumps(payload).encode("utf-8") if payload is not None else None
    headers = {"Authorization": f"Bearer {api_key}", "Accept": "application/json"}
    if data is not None:
        headers["Content-Type"] = "application/json"
    req = Request(url, data=data, headers=headers, method=method)
    try:
        with urlopen(req, timeout=120) as response:
            return response.read(), response.headers.get("Content-Type", "")
    except HTTPError as exc:
        body = exc.read().decode("utf-8", errors="replace").strip()
        raise VideoError(f"HTTP {exc.code} {method} {url}: {body or exc.reason}") from exc
    except URLError as exc:
        raise VideoError(f"Network error during {method} {url}: {exc.reason}") from exc


def request_json(api_key: str, method: str, url: str, payload: dict[str, Any] | None = None) -> dict[str, Any]:
    raw, _ = request(api_key, method, url, payload)
    try:
        parsed = json.loads(raw)
    except json.JSONDecodeError as exc:
        preview = raw[:500].decode("utf-8", errors="replace")
        raise VideoError(f"Expected JSON from {method} {url}, received: {preview}") from exc
    if not isinstance(parsed, dict):
        raise VideoError(f"Expected a JSON object from {method} {url}")
    return parsed


def model_ids(response: dict[str, Any]) -> set[str]:
    items = response.get("data", response.get("models", []))
    if isinstance(items, dict):
        items = list(items.values())
    if not isinstance(items, list):
        return set()
    return {str(item.get("id") or item.get("name")) for item in items if isinstance(item, dict)}


def verify_model(api_key: str, base_url: str, model: str) -> None:
    models = request_json(api_key, "GET", f"{base_url}/models")
    if model not in model_ids(models):
        raise VideoError(f"API key is valid but model {model!r} was not returned by GET /models; verify that the token belongs to the grok group")
    print(f"Model verified: {model}", flush=True)


def image_value(value: str) -> str:
    if value.startswith("data:image/") or value.startswith("http://") or value.startswith("https://"):
        return value
    path = Path(value).expanduser().resolve()
    if not path.is_file():
        raise VideoError(f"Image file does not exist: {path}")
    mime = mimetypes.guess_type(path.name)[0]
    if not mime or not mime.startswith("image/"):
        raise VideoError(f"Cannot determine a supported image MIME type: {path}")
    encoded = base64.b64encode(path.read_bytes()).decode("ascii")
    return f"data:{mime};base64,{encoded}"


def first_value(data: dict[str, Any], keys: tuple[str, ...]) -> Any:
    containers = [data]
    for key in ("data", "result", "task"):
        nested = data.get(key)
        if isinstance(nested, dict):
            containers.append(nested)
    for container in containers:
        for key in keys:
            value = container.get(key)
            if value is not None and value != "":
                return value
    return None


def task_id_from(data: dict[str, Any]) -> str:
    value = first_value(data, ("id", "task_id", "taskId", "video_id"))
    if value is None:
        raise VideoError(f"Create response did not contain a task ID: {json.dumps(data, ensure_ascii=False)}")
    return str(value)


def task_status(data: dict[str, Any]) -> str:
    value = first_value(data, ("status", "state", "task_status"))
    return str(value).lower() if value is not None else "unknown"


def failure_detail(data: dict[str, Any]) -> str:
    value = first_value(data, ("error", "message", "detail", "failure_reason", "reason"))
    if isinstance(value, (dict, list)):
        return json.dumps(value, ensure_ascii=False)
    return str(value) if value is not None else json.dumps(data, ensure_ascii=False)


def safe_task_id(task_id: str) -> str:
    return re.sub(r"[^A-Za-z0-9._-]+", "_", task_id).strip("._") or "task"


def output_path(args: argparse.Namespace, task_id: str) -> Path:
    if args.output:
        return Path(args.output).expanduser().resolve()
    date = time.strftime("%Y-%m-%d")
    filename = f"{date}_{args.resolution}_{args.seconds}s_{safe_task_id(task_id)}.mp4"
    return (Path.cwd() / "outputs" / "grok-video" / filename).resolve()


def poll(api_key: str, base_url: str, task_id: str, interval: float, timeout: float) -> dict[str, Any]:
    started = time.monotonic()
    last_status = None
    task_url = f"{base_url}/videos/{quote(task_id, safe='')}"
    while True:
        data = request_json(api_key, "GET", task_url)
        status = task_status(data)
        if status != last_status:
            print(f"Task {task_id}: {status}", flush=True)
            last_status = status
        if status in SUCCESS_STATES:
            return data
        if status in FAILURE_STATES:
            raise VideoError(f"Task {task_id} ended with status {status}: {failure_detail(data)}")
        elapsed = time.monotonic() - started
        if elapsed >= timeout:
            raise VideoError(f"Timed out after {timeout:g}s waiting for task {task_id}; resume with --task-id {task_id}")
        time.sleep(min(interval, max(0.0, timeout - elapsed)))


def download(api_key: str, base_url: str, task_id: str, destination: Path) -> Path:
    destination.parent.mkdir(parents=True, exist_ok=True)
    raw, content_type = request(api_key, "GET", f"{base_url}/videos/{quote(task_id, safe='')}/content")
    if not raw:
        raise VideoError(f"Downloaded content for task {task_id} is empty")
    if "json" in content_type.lower():
        preview = raw[:1000].decode("utf-8", errors="replace")
        raise VideoError(f"Content endpoint returned JSON instead of MP4 for task {task_id}: {preview}")
    temporary = destination.with_suffix(destination.suffix + ".part")
    try:
        temporary.write_bytes(raw)
        if temporary.stat().st_size == 0:
            raise VideoError(f"Downloaded content for task {task_id} is empty")
        temporary.replace(destination)
    finally:
        if temporary.exists():
            temporary.unlink()
    return destination


def configure_key() -> int:
    key = getpass.getpass(f"Enter {API_KEY_ENV}: ").strip()
    if not key:
        raise VideoError("No API key entered")
    if platform.system() != "Windows":
        raise VideoError(f"On macOS/Linux, export {API_KEY_ENV} through your shell or secret manager; this command only writes the Windows user environment")
    subprocess.run(["setx", API_KEY_ENV, key], check=True)
    print(f"Saved {API_KEY_ENV} to the Windows user environment. Open a new terminal before generating video.")
    return 0


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("prompt", nargs="?", help="Video prompt; omitted only with --task-id or --configure-key")
    parser.add_argument("--input-reference", help="Single first-frame image path, URL, or data URL")
    parser.add_argument("--reference-image", action="append", default=[], help="Reference image; repeat up to 7 times")
    parser.add_argument("--seconds", type=int, default=4, choices=range(1, 11))
    parser.add_argument("--aspect-ratio", default="16:9", choices=ALLOWED_ASPECT_RATIOS)
    parser.add_argument("--resolution", default="480p", choices=ALLOWED_RESOLUTIONS)
    parser.add_argument("--model", default=DEFAULT_MODEL)
    parser.add_argument("--base-url", default=os.environ.get("AILILI_GROK_VIDEO_BASE_URL", DEFAULT_BASE_URL))
    parser.add_argument("--poll-interval", type=float, default=5.0)
    parser.add_argument("--timeout", type=float, default=1800.0)
    parser.add_argument("--output", help="Output MP4 path")
    parser.add_argument("--task-id", help="Resume an existing task without creating another")
    parser.add_argument("--configure-key", action="store_true", help="Persistently set the key on Windows")
    args = parser.parse_args()
    if args.configure_key:
        return args
    if "billing" in args.model.lower():
        parser.error("models containing 'billing' are forbidden")
    if args.poll_interval <= 0 or args.timeout <= 0:
        parser.error("--poll-interval and --timeout must be positive")
    if args.input_reference and args.reference_image:
        parser.error("--input-reference cannot be combined with --reference-image")
    if len(args.reference_image) > 7:
        parser.error("at most 7 --reference-image values are allowed")
    if not args.task_id and not args.prompt:
        parser.error("prompt is required unless --task-id is used")
    return args


def main() -> int:
    args = parse_args()
    if args.configure_key:
        return configure_key()
    api_key = os.environ.get(API_KEY_ENV, "").strip()
    if not api_key:
        raise VideoError(f"Missing {API_KEY_ENV}; configure it in the environment before running this skill")
    base_url = args.base_url.rstrip("/")
    verify_model(api_key, base_url, args.model)
    if args.task_id:
        task_id = args.task_id
    else:
        payload: dict[str, Any] = {
            "model": args.model,
            "prompt": args.prompt,
            "seconds": str(args.seconds),
            "aspect_ratio": args.aspect_ratio,
            "resolution": args.resolution,
        }
        if args.input_reference:
            payload["input_reference"] = image_value(args.input_reference)
        if args.reference_image:
            payload["reference_images"] = [image_value(value) for value in args.reference_image]
        created = request_json(api_key, "POST", f"{base_url}/videos", payload)
        task_id = task_id_from(created)
        print(f"Task created: {task_id}", flush=True)
    poll(api_key, base_url, task_id, args.poll_interval, args.timeout)
    destination = download(api_key, base_url, task_id, output_path(args, task_id))
    size = destination.stat().st_size
    print(f"Downloaded: {destination} ({size} bytes)", flush=True)
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (VideoError, OSError, subprocess.SubprocessError) as exc:
        print(f"Error: {exc}", file=sys.stderr)
        raise SystemExit(1)
