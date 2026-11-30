#!/usr/bin/env python3
"""Generate the small glTF lamp part library used by assets/lamps/catalog.json.

The engine renderer consumes one primitive per material, so every generated
model is a single mesh primitive assembled from boxes/cylinders/cones/spheres.
Run from the repository root: python tools/gen_lamp_models.py
"""
from __future__ import annotations

import base64
import json
import math
import pathlib
import struct

ROOT = pathlib.Path(__file__).resolve().parents[1] / "assets" / "models" / "props"


class MeshBuilder:
    def __init__(self) -> None:
        self.positions: list[tuple[float, float, float]] = []
        self.normals: list[tuple[float, float, float]] = []
        self.indices: list[int] = []

    def _add_vertex(self, p, n):
        self.positions.append((float(p[0]), float(p[1]), float(p[2])))
        self.normals.append((float(n[0]), float(n[1]), float(n[2])))
        return len(self.positions) - 1

    def quad(self, a, b, c, d, normal):
        ia = self._add_vertex(a, normal)
        ib = self._add_vertex(b, normal)
        ic = self._add_vertex(c, normal)
        id_ = self._add_vertex(d, normal)
        self.indices += [ia, ib, ic, ia, ic, id_]

    def box(self, center, size):
        cx, cy, cz = center
        hx, hy, hz = (v * 0.5 for v in size)
        x0, x1 = cx - hx, cx + hx
        y0, y1 = cy - hy, cy + hy
        z0, z1 = cz - hz, cz + hz
        self.quad((x1, y0, z1), (x1, y0, z0), (x1, y1, z0), (x1, y1, z1), (1, 0, 0))
        self.quad((x0, y0, z0), (x0, y0, z1), (x0, y1, z1), (x0, y1, z0), (-1, 0, 0))
        self.quad((x0, y1, z1), (x1, y1, z1), (x1, y1, z0), (x0, y1, z0), (0, 1, 0))
        self.quad((x0, y0, z0), (x1, y0, z0), (x1, y0, z1), (x0, y0, z1), (0, -1, 0))
        self.quad((x0, y0, z1), (x1, y0, z1), (x1, y1, z1), (x0, y1, z1), (0, 0, 1))
        self.quad((x1, y0, z0), (x0, y0, z0), (x0, y1, z0), (x1, y1, z0), (0, 0, -1))

    def cylinder(self, center_x, center_z, y0, y1, radius, segments=24, caps=True):
        for i in range(segments):
            a0 = 2 * math.pi * i / segments
            a1 = 2 * math.pi * (i + 1) / segments
            x0, z0 = center_x + math.cos(a0) * radius, center_z + math.sin(a0) * radius
            x1, z1 = center_x + math.cos(a1) * radius, center_z + math.sin(a1) * radius
            n0 = (math.cos(a0), 0, math.sin(a0))
            n1 = (math.cos(a1), 0, math.sin(a1))
            ia = self._add_vertex((x0, y0, z0), n0)
            ib = self._add_vertex((x0, y1, z0), n0)
            ic = self._add_vertex((x1, y1, z1), n1)
            id_ = self._add_vertex((x1, y0, z1), n1)
            self.indices += [ia, ib, ic, ia, ic, id_]
        if caps:
            self.disc(center_x, center_z, y0, radius, segments, (0, -1, 0))
            self.disc(center_x, center_z, y1, radius, segments, (0, 1, 0))

    def disc(self, cx, cz, y, radius, segments, normal):
        center = self._add_vertex((cx, y, cz), normal)
        first = None
        prev = None
        for i in range(segments + 1):
            a = 2 * math.pi * i / segments
            idx = self._add_vertex((cx + math.cos(a) * radius, y, cz + math.sin(a) * radius), normal)
            if first is None:
                first = idx
            elif prev is not None:
                if normal[1] > 0:
                    self.indices += [center, idx, prev]
                else:
                    self.indices += [center, prev, idx]
            prev = idx
        _ = first

    def frustum(self, cx, cz, y_top, y_bottom, r_top, r_bottom, segments=32, caps=True):
        slope = (r_bottom - r_top) / max(y_top - y_bottom, 1e-5)
        for i in range(segments):
            a0 = 2 * math.pi * i / segments
            a1 = 2 * math.pi * (i + 1) / segments
            c0, s0 = math.cos(a0), math.sin(a0)
            c1, s1 = math.cos(a1), math.sin(a1)
            n0 = (c0, slope, s0)
            n1 = (c1, slope, s1)
            ln = math.sqrt(n0[0] ** 2 + n0[1] ** 2 + n0[2] ** 2)
            n0 = (n0[0] / ln, n0[1] / ln, n0[2] / ln)
            ln = math.sqrt(n1[0] ** 2 + n1[1] ** 2 + n1[2] ** 2)
            n1 = (n1[0] / ln, n1[1] / ln, n1[2] / ln)
            ia = self._add_vertex((cx + c0 * r_bottom, y_bottom, cz + s0 * r_bottom), n0)
            ib = self._add_vertex((cx + c0 * r_top, y_top, cz + s0 * r_top), n0)
            ic = self._add_vertex((cx + c1 * r_top, y_top, cz + s1 * r_top), n1)
            id_ = self._add_vertex((cx + c1 * r_bottom, y_bottom, cz + s1 * r_bottom), n1)
            self.indices += [ia, ib, ic, ia, ic, id_]
        if caps:
            self.disc(cx, cz, y_bottom, r_bottom, segments, (0, -1, 0))
            self.disc(cx, cz, y_top, r_top, segments, (0, 1, 0))

    def sphere(self, center, radius, rings=16, segments=24):
        cx, cy, cz = center
        verts = []
        for r in range(rings + 1):
            phi = math.pi * r / rings
            y = math.cos(phi)
            rr = math.sin(phi)
            for s in range(segments + 1):
                theta = 2 * math.pi * s / segments
                n = (rr * math.cos(theta), y, rr * math.sin(theta))
                verts.append(self._add_vertex((cx + n[0] * radius, cy + n[1] * radius, cz + n[2] * radius), n))
        stride = segments + 1
        for r in range(rings):
            for s in range(segments):
                a = verts[r * stride + s]
                b = verts[r * stride + s + 1]
                c = verts[(r + 1) * stride + s + 1]
                d = verts[(r + 1) * stride + s]
                self.indices += [a, b, c, a, c, d]


def write_gltf(name: str, mesh: MeshBuilder, color, material_name: str):
    positions = b"".join(struct.pack("<3f", *p) for p in mesh.positions)
    normals = b"".join(struct.pack("<3f", *n) for n in mesh.normals)
    indices = b"".join(struct.pack("<H", i) for i in mesh.indices)
    chunks = []
    views = []
    offset = 0
    for data in (positions, normals, indices):
        pad = (-len(data)) % 4
        chunks.append(data + b"\0" * pad)
        views.append({"buffer": 0, "byteOffset": offset, "byteLength": len(data)})
        offset += len(data) + pad
    blob = b"".join(chunks)
    xs = [p[0] for p in mesh.positions]
    ys = [p[1] for p in mesh.positions]
    zs = [p[2] for p in mesh.positions]
    doc = {
        "asset": {"version": "2.0", "generator": "project-engine tools/gen_lamp_models.py"},
        "buffers": [{"uri": "data:application/octet-stream;base64," + base64.b64encode(blob).decode(), "byteLength": len(blob)}],
        "bufferViews": views,
        "accessors": [
            {"bufferView": 0, "componentType": 5126, "count": len(mesh.positions), "type": "VEC3", "min": [min(xs), min(ys), min(zs)], "max": [max(xs), max(ys), max(zs)]},
            {"bufferView": 1, "componentType": 5126, "count": len(mesh.normals), "type": "VEC3"},
            {"bufferView": 2, "componentType": 5123, "count": len(mesh.indices), "type": "SCALAR"},
        ],
        "materials": [{"name": material_name, "pbrMetallicRoughness": {"baseColorFactor": list(color) + [1.0], "metallicFactor": 0.0, "roughnessFactor": 0.8}, "doubleSided": True}],
        "meshes": [{"name": name + "_mesh", "primitives": [{"attributes": {"POSITION": 0, "NORMAL": 1}, "indices": 2, "material": 0}]}],
        "nodes": [{"name": name, "mesh": 0}],
        "scenes": [{"nodes": [0]}],
        "scene": 0,
    }
    path = ROOT / (name + ".gltf")
    path.write_text(json.dumps(doc, separators=(",", ":")), encoding="utf-8")
    print(path.relative_to(ROOT.parent.parent.parent))


def body_table():
    m = MeshBuilder()
    m.cylinder(0, 0, 0.0, 0.06, 0.18, 32)
    m.cylinder(0, 0, 0.06, 0.52, 0.035, 20)
    m.cylinder(0, 0, 0.52, 0.55, 0.045, 20)
    write_gltf("lamp_body_ceramic", m, (0.92, 0.89, 0.80), "ceramic")


def body_floor():
    m = MeshBuilder()
    m.cylinder(0, 0, 0.0, 0.05, 0.24, 32)
    m.cylinder(0, 0, 0.05, 1.35, 0.028, 20)
    m.cylinder(0, 0, 1.35, 1.38, 0.04, 20)
    write_gltf("lamp_body_floor_steel", m, (0.62, 0.66, 0.72), "metal_steel")


def body_pendant():
    m = MeshBuilder()
    m.cylinder(0, 0, 0.0, 0.04, 0.12, 24)
    m.box((0, -0.25, 0), (0.018, 0.5, 0.018))
    m.cylinder(0, 0, -0.52, -0.50, 0.04, 20)
    write_gltf("lamp_body_pendant_brass", m, (0.72, 0.55, 0.28), "brass")


def shade_small():
    m = MeshBuilder()
    m.frustum(0, 0, 0.0, -0.22, 0.10, 0.16, 32, caps=False)
    write_gltf("lamp_shade_linen_small", m, (0.88, 0.81, 0.66), "cloth")


def shade_wide():
    m = MeshBuilder()
    m.frustum(0, 0, 0.0, -0.28, 0.12, 0.24, 32, caps=False)
    write_gltf("lamp_shade_linen_wide", m, (0.94, 0.88, 0.76), "cloth")


def shade_industrial():
    m = MeshBuilder()
    m.frustum(0, 0, 0.0, -0.18, 0.08, 0.15, 32, caps=False)
    m.cylinder(0, 0, -0.19, -0.18, 0.15, 32)
    write_gltf("lamp_shade_metal_industrial", m, (0.32, 0.35, 0.38), "metal_steel")


def shade_cone():
    m = MeshBuilder()
    m.frustum(0, 0, 0.0, -0.25, 0.07, 0.19, 32, caps=False)
    m.cylinder(0, 0, -0.26, -0.25, 0.19, 32)
    write_gltf("lamp_shade_cone_black", m, (0.09, 0.10, 0.12), "metal_steel")


def shade_drum():
    m = MeshBuilder()
    m.frustum(0, 0, 0.0, -0.24, 0.20, 0.24, 32, caps=False)
    m.cylinder(0, 0, -0.25, -0.24, 0.24, 32)
    write_gltf("lamp_shade_drum_cream", m, (0.96, 0.86, 0.64), "cloth")


def shade_globe():
    m = MeshBuilder()
    m.sphere((0, -0.17, 0), 0.18, rings=16, segments=24)
    m.cylinder(0, 0, -0.02, 0.0, 0.055, 20)
    write_gltf("lamp_shade_globe_frosted", m, (0.88, 0.94, 1.0), "glass")


def glass_fragment():
    m = MeshBuilder()
    # A small flat shard; the lamp break logic scales a handful of these.
    m.box((0.0, 0.0, 0.0), (0.055, 0.012, 0.032))
    write_gltf("glass_fragment", m, (0.78, 0.90, 0.96), "glass")


def bulb_warm():
    m = MeshBuilder()
    m.sphere((0, 0, 0), 0.058)
    m.cylinder(0, 0, -0.085, -0.045, 0.028, 16)
    write_gltf("lamp_bulb_e26_warm", m, (1.0, 0.84, 0.58), "glass")


def bulb_clear():
    m = MeshBuilder()
    m.sphere((0, 0, 0), 0.052)
    m.cylinder(0, 0, -0.08, -0.04, 0.026, 16)
    write_gltf("lamp_bulb_e26_clear", m, (0.90, 0.95, 1.0), "glass")


def bulb_globe():
    m = MeshBuilder()
    m.sphere((0, 0, 0), 0.082)
    m.cylinder(0, 0, -0.105, -0.06, 0.03, 16)
    write_gltf("lamp_bulb_e27_globe", m, (1.0, 0.95, 0.82), "glass")


if __name__ == "__main__":
    ROOT.mkdir(parents=True, exist_ok=True)
    body_table()
    body_floor()
    body_pendant()
    shade_small()
    shade_wide()
    shade_industrial()
    shade_cone()
    shade_drum()
    shade_globe()
    bulb_warm()
    bulb_clear()
    bulb_globe()
    glass_fragment()
