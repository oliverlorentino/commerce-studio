"""Inspect the actual downloaded STEP independently of the model's feature list."""
from math import isclose, pi
from pathlib import Path
from tempfile import TemporaryDirectory
from zipfile import ZipFile
import sys

import cadquery as cq


def verify(package: Path):
    with ZipFile(package) as archive:
        inspect(package, archive.read("design.step"))


def inspect(package, data):
    with TemporaryDirectory() as work:
        path = Path(work) / "part.step"
        path.write_bytes(data)
        shape = cq.importers.importStep(str(path)).val()

    assert shape.isValid() and len(shape.Solids()) == 1, package
    body = shape.Solids()[0]
    box = body.BoundingBox()
    w, d, h = box.xlen, box.ylen, box.zlen

    def inside(x, y, z):
        return body.isInside((box.xmin+w/2+x, box.ymin+d/2+y, box.zmin+z))

    if package.stem == "宠物纪念钥匙扣":
        target = (45, 26, 3)
        expected = (45*26-(4-pi)*4**2-pi*2**2)*3
        for z in (0.05, 1.5, 2.95):
            assert not inside(-17.5, 0, z)
            for sign in (-1, 1):
                assert not inside(-17.5, sign*1.98, z)
                assert inside(-17.5, sign*2.02, z)
                assert not inside(-17.5+sign*1.98, 0, z)
                assert inside(-17.5+sign*2.02, 0, z)
    elif package.stem == "桌面理线器":
        target = (60, 22, 14)
        expected = None  # The outside corners can be rounded.
        for x in (-18, 0, 18):
            for y in (-10.9, 0, 10.9):
                assert inside(x, y, 5.98)
                assert not inside(x, y, 6.02)
                for sign in (-1, 1):
                    assert not inside(x+sign*2.98, y, 10)
                    assert inside(x+sign*3.02, y, 10)
    elif package.stem == "旅行首饰托盘":
        target = (90, 60, 16)
        expected = (90*60-(4-pi)*8**2)*16 - (84*54-(4-pi)*5**2)*13
        assert inside(0, 0, 2.98) and not inside(0, 0, 3.02)
        for sign in (-1, 1):
            assert inside(sign*42.02, 0, 10) and not inside(sign*41.98, 0, 10)
            assert inside(0, sign*27.02, 10) and not inside(0, sign*26.98, 10)
    else:
        raise ValueError(package)

    for actual, nominal in zip((w, d, h), target):
        assert abs(actual-nominal) < 0.001, (actual, nominal)
    if expected is not None:
        assert isclose(body.Volume(), expected, abs_tol=0.01), (body.Volume(), expected)
    print(f"{package.stem} OK | XYZ {w:g} × {d:g} × {h:g} mm | 1 solid | "
          f"{len(body.Faces())} faces | {body.Volume():.3f} mm³")


if __name__ == "__main__":
    if __debug__ is False:
        raise RuntimeError("Run this test with assertions enabled")
    if sys.argv[1] == "--stdin":
        inspect(Path(sys.argv[2]), sys.stdin.buffer.read())
        sys.exit(0)
    packages = list(Path(sys.argv[1]).glob("*.zip"))
    assert packages
    for package in packages:
        verify(package)
