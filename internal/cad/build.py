"""Fixed CadQuery program. Input contains bounded numeric features, never code."""
import json
import math
import resource
import sys

resource.setrlimit(resource.RLIMIT_CPU, (20, 22))
resource.setrlimit(resource.RLIMIT_FSIZE, (12 << 20, 12 << 20))

import cadquery as cq


def reject(index, reason):
    print(json.dumps({"Invalid": index, "Reason": reason}))
    sys.exit(0)


def prism(f):
    w, d, r = f["Width"], f["Depth"], f["Radius"]
    plane = cq.Workplane("XY", origin=(f["X"], f["Y"], f["Z"]))
    if r == 0:
        profile = plane.rect(w, d)
    elif 2*r == min(w, d):
        if w == d:
            profile = plane.circle(r)
        else:
            profile = plane.slot2D(max(w, d), 2*r, 0 if w > d else 90)
    else:
        return plane.rect(w, d).extrude(f["Height"]).edges("|Z").fillet(r)
    return profile.extrude(f["Height"])


def measure(obj):
    shape = obj.val()
    if not shape.isValid() or len(shape.Solids()) != 1:
        raise ValueError("expected one solid")
    b = shape.BoundingBox()
    return [b.xlen, b.ylen, b.zlen], shape.Volume(), b.zmin


part = None
volume = 0
for index, feature in enumerate(json.load(sys.stdin), 1):
    try:
        tool = prism(feature)
        if part is None:
            part = tool
        elif feature["Op"] == "cut":
            part = part.cut(tool)
        else:
            part = part.union(tool)
        size, new_volume, zmin = measure(part)
        if new_volume <= 0 or abs(new_volume - volume) < 1e-5:
            reject(index, "unchanged")
        volume = new_volume
    except Exception:
        reject(index, "invalid")

cq.exporters.export(part, "body.step")
reloaded = cq.importers.importStep("body.step")
actual, v, bottom = measure(reloaded)
if not all(math.isclose(a, b, rel_tol=1e-6, abs_tol=1e-5)
           for a, b in zip(size+[volume, zmin], actual+[v, bottom])):
    reject(index, "roundtrip")
part.val().exportStl("body.stl", tolerance=0.015, angularTolerance=0.1,
                     relative=False, parallel=False)
# Measure actual horizontal pocket floors in the re-imported B-rep.
# A cutter overrun is appropriate for a through hole, never for a blind floor.
levels = [face.Center().z - bottom
          for face in reloaded.val().Faces()
          if face.geomType() == "PLANE" and face.normalAt().z > 0.999999
          and bottom+1e-5 < face.Center().z < bottom+actual[2]-1e-5]
print(json.dumps({"Size": actual, "Volume": v, "Bottom": bottom,
                  "Floor": min(levels, default=0)}))
