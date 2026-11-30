#!/usr/bin/env python3
"""Generate the small neutral block used by the procedural museum corridor and stick figure."""
from __future__ import annotations

import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import gen_lamp_models as base  # noqa: E402

base.ROOT = pathlib.Path(__file__).resolve().parents[1] / "assets" / "models" / "museum"
base.ROOT.mkdir(parents=True, exist_ok=True)

m = base.MeshBuilder()
m.box((0, 0, 0), (1, 1, 1))
base.write_gltf("block", m, (0.42, 0.43, 0.46), "museum_block")
