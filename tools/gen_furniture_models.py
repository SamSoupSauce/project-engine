#!/usr/bin/env python3
"""Generate the side-table frame and drawer glTF models used by ticket 0034."""
from __future__ import annotations

import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import gen_lamp_models as base  # noqa: E402

base.ROOT = pathlib.Path(__file__).resolve().parents[1] / "assets" / "models" / "furniture"
base.ROOT.mkdir(parents=True, exist_ok=True)


def side_table_frame() -> None:
    m = base.MeshBuilder()
    # Top slab and four legs.
    m.box((0, 0.80, 0), (0.70, 0.06, 0.52))
    for x in (-0.29, 0.29):
        for z in (-0.20, 0.20):
            m.box((x, 0.38, z), (0.06, 0.76, 0.06))
    # Front and back aprons visually frame the two drawer openings.
    m.box((0, 0.48, 0.22), (0.62, 0.05, 0.04))
    m.box((0, 0.30, 0.22), (0.62, 0.05, 0.04))
    base.write_gltf("side_table_frame", m, (0.45, 0.28, 0.15), "wood")


def side_table_drawer() -> None:
    m = base.MeshBuilder()
    # Open-top drawer box: bottom, back, two sides, front, and a pull.
    m.box((0, -0.08, 0), (0.54, 0.02, 0.42))
    m.box((0, 0.00, -0.21), (0.54, 0.16, 0.02))
    m.box((-0.26, 0.00, 0), (0.02, 0.16, 0.42))
    m.box((0.26, 0.00, 0), (0.02, 0.16, 0.42))
    m.box((0, 0.00, 0.21), (0.54, 0.16, 0.025))
    m.box((0, 0.02, 0.24), (0.14, 0.025, 0.025))
    base.write_gltf("side_table_drawer", m, (0.52, 0.34, 0.19), "wood")


if __name__ == "__main__":
    side_table_frame()
    side_table_drawer()
