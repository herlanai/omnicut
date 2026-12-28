"""Single local Qwen3-TTS session. Only acknowledgments go to stdout."""
import hashlib
import json
from pathlib import Path
import re
import sys

reply = sys.stdout
sys.stdout = sys.stderr
from huggingface_hub import snapshot_download
from mlx_audio.tts.utils import load_model
import numpy as np
import soundfile as sf

install = sys.argv[1] == "install"
model_dir = snapshot_download(
    "mlx-community/Qwen3-TTS-12Hz-0.6B-CustomVoice-4bit",
    revision="08c72cad5e2fd0f41730c8bd1f28149585e46361",
    local_files_only=not install,
    allow_patterns=["*.json", "*.txt", "*.safetensors"],
)
if install:
    for name, expected in {
        "model.safetensors": "4ab02a20be381700f6e73dbb5efdc424cadf9f1d0652cbffd662872ea41e296a",
        "speech_tokenizer/model.safetensors": "836b7b357f5ea43e889936a3709af68dfe3751881acefe4ecf0dbd30ba571258",
    }.items():
        with (Path(model_dir) / name).open("rb") as source:
            if hashlib.file_digest(source, "sha256").hexdigest() != expected:
                raise ValueError(f"Invalid weights: {name}")

model = load_model(model_dir)
if model.tokenizer is None or model.speech_tokenizer is None:
    raise RuntimeError("Missing Qwen3-TTS tokenizer")
if install:
    sys.exit(0)

def segments(text):
    pending = ""
    for part in re.split(r"(?<=[。！？.!?])\s*|\n+", text):
        if len(pending) + len(part) > 180 and pending:
            yield pending
            pending = ""
        pending = (pending + " " + part).strip()
        while len(pending) > 180:
            split = max(pending.rfind(" ", 90, 180), pending.rfind("，", 90, 180))
            split = split + 1 if split > 0 else 180
            yield pending[:split]
            pending = pending[split:].strip()
    if pending:
        yield pending

for line in sys.stdin:
    request = json.loads(line)
    with sf.SoundFile(sys.argv[1], "w", samplerate=24000, channels=1, subtype="PCM_16") as output:
        for text in segments(request["text"]):
            for chunk in model.generate_custom_voice(
                text=text, speaker=request["speaker"], language=request["language"]
            ):
                if chunk.sample_rate != 24000:
                    raise ValueError("Unexpected sampling rate")
                output.write(np.asarray(chunk.audio, dtype=np.float32).reshape(-1))
        if not output.tell():
            raise ValueError("Empty speech")
    print("ok", file=reply, flush=True)
