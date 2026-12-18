import * as THREE from "three";
import { GLTFLoader } from "three/examples/jsm/loaders/GLTFLoader.js";
import { STLLoader } from "three/examples/jsm/loaders/STLLoader.js";

import { FontLoader } from "three/examples/jsm/loaders/FontLoader.js";
import { TextGeometry } from "three/examples/jsm/geometries/TextGeometry.js";
import fontData from "three/examples/fonts/helvetiker_regular.typeface.json";
import { Product, Design, asset } from "./model";
const font = new FontLoader().parse(fontData);
export async function source(url: string, signal?: AbortSignal) {
  const response = await fetch(url, { signal });
  if (!response.ok) throw Error("读取模型失败");
  const file = await response.arrayBuffer();
  if (new DataView(file).getUint32(0, true) === 0x46546c67) {
    const manager = new THREE.LoadingManager();
    manager.setURLModifier((uri) => {
      if (!uri.startsWith("blob:") && !uri.startsWith("data:"))
        throw Error("请选择内嵌纹理的 GLB");
      return uri;
    });
    return (await new GLTFLoader(manager).parseAsync(file, "")).scene;
  }
  const geometry = new STLLoader().parse(file);
  if (!geometry.attributes.position.count) throw Error("无有效三角面");
  const mesh = new THREE.Mesh(
    geometry,
    new THREE.MeshStandardMaterial({ color: 0xd2b794 }),
  );
  mesh.rotation.x = -Math.PI / 2;
  return mesh;
}
export function modelUrl(id: string, p: Product, d: Design) {
  return d.Model
    ? asset(id, d.Model)
    : p.Sample
      ? "/samples/" + p.Sample + ".glb"
      : "";
}
export async function assemble(url: string, d: Design) {
  const body = url ? await source(url) : undefined;
  try {
    return compose(body, d);
  } catch (error) {
    if (body) dispose(body);
    throw error;
  }
}
export function compose(body: THREE.Object3D | undefined, d: Design) {
  const group = new THREE.Group();
  const base = body ? d.Base : d.Base || 80;
  if (body) {
    const original = new THREE.Box3().setFromObject(body, true);
    const size = original.getSize(new THREE.Vector3());
    if (!Number.isFinite(size.length()) || size.y <= 0)
      throw Error("模型高度无效");
    const scale = d.Height / size.y;
    const center = original.getCenter(new THREE.Vector3());
    const holder = new THREE.Group();
    holder.add(body);
    holder.scale.setScalar(scale);
    holder.position.set(
      -center.x * scale,
      -original.min.y * scale + (base ? 8 : 0),
      -center.z * scale,
    );
    group.add(holder);
  }
  if (base) {
    const plate = new THREE.Mesh(
      new THREE.CylinderGeometry(base / 2, base / 2, 8, 96),
      new THREE.MeshStandardMaterial({ color: 0xad8050, roughness: 0.6 }),
    );
    plate.position.y = 4;
    group.add(plate);
    if (d.Label.trim()) {
      const geo = new TextGeometry(d.Label, {
        font,
        size: 5,
        depth: 0.8,
        curveSegments: 6,
        bevelEnabled: false,
      });
      geo.center();
      geo.computeBoundingBox();
      const width = geo.boundingBox!.getSize(new THREE.Vector3()).x;
      const label = new THREE.Mesh(
        geo,
        new THREE.MeshStandardMaterial({ color: 0x38261d }),
      );
      // A flat inset plate keeps the name visible below the model.
      const plaque = new THREE.Mesh(
        new THREE.BoxGeometry(base * 0.6, 7, base * 0.035 + 1),
        plate.material,
      );
      plaque.position.set(0, 4, base / 2 - base * 0.0175);
      group.add(plaque);
      const factor = Math.min(0.82, (base * 0.52) / width);
      label.scale.set(factor, factor, 1);
      label.position.set(0, 4, base / 2 + 0.8);
      group.add(label);
    }
  }
  return group;
}
export function inspect(group: THREE.Object3D) {
  group.updateMatrixWorld(true);
  const size = new THREE.Box3()
    .setFromObject(group, true)
    .getSize(new THREE.Vector3());
  let triangles = 0,
    parts = 0,
    degenerate = 0,
    open = 0,
    skipped = false;
  group.traverse((obj) => {
    if (!(obj instanceof THREE.Mesh)) return;
    const g: THREE.BufferGeometry = obj.geometry;
    const pos = g.attributes.position;
    const count = g.index?.count ?? pos.count;
    parts++;
    triangles += Math.floor(count / 3);
    if (triangles > 150000) {
      skipped = true;
      return;
    }
    const edges = new Map<string, number>();
    const point = (i: number) =>
      new THREE.Vector3()
        .fromBufferAttribute(pos, g.index ? g.index.getX(i) : i)
        .applyMatrix4(obj.matrixWorld);
    for (let i = 0; i + 2 < count; i += 3) {
      const points = [point(i), point(i + 1), point(i + 2)];
      const ids = points.map((v) =>
        v
          .toArray()
          .map((n) => Math.round(n * 10000))
          .join(","),
      );
      if (new THREE.Triangle(...points).getArea() < 1e-8) degenerate++;
      for (let j = 0; j < 3; j++) {
        const key = [ids[j], ids[(j + 1) % 3]].sort().join("|");
        edges.set(key, (edges.get(key) || 0) + 1);
      }
    }
    for (const n of edges.values()) if (n !== 2) open++;
  });
  return {
    size: size
      .toArray()
      .map((n) => n.toFixed(1))
      .join(" × "),
    parts,
    triangles,
    check: skipped
      ? "大模型跳过边检查"
      : open + " 条边使用次数异常，" + degenerate + " 个退化面",
  };
}
export async function exportModel(group: THREE.Group, format: "glb" | "stl") {
  const copy = group.clone();
  if (format === "stl") {
    copy.rotation.x = Math.PI / 2;
    copy.updateMatrixWorld(true);
    const { STLExporter } =
      await import("three/examples/jsm/exporters/STLExporter.js");
    const result = new STLExporter().parse(copy, { binary: true });
    return new Blob([result.buffer as ArrayBuffer], { type: "model/stl" });
  }
  copy.scale.setScalar(0.001);
  const { GLTFExporter } =
    await import("three/examples/jsm/exporters/GLTFExporter.js");
  const glb = (await new GLTFExporter().parseAsync(copy, {
    binary: true,
  })) as ArrayBuffer;
  return new Blob([glb], { type: "model/gltf-binary" });
}
export function dispose(group: THREE.Object3D) {
  const resources = new Set<
    THREE.BufferGeometry | THREE.Material | THREE.Texture
  >();
  group.traverse((item) => {
    if (!(item instanceof THREE.Mesh)) return;
    resources.add(item.geometry);
    for (const mat of [item.material].flat()) {
      resources.add(mat);
      for (const value of Object.values(mat))
        if (value instanceof THREE.Texture) resources.add(value);
    }
  });
  for (const resource of resources) {
    if (
      resource instanceof THREE.Texture &&
      typeof ImageBitmap !== "undefined" &&
      resource.image instanceof ImageBitmap
    )
      resource.image.close();
    resource.dispose();
  }
}
