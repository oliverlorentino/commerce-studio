import React, { useEffect, useRef, useState } from "react";
import * as THREE from "three";
import { OrbitControls } from "three/examples/jsm/controls/OrbitControls.js";
import { inspect } from "./geometry";
export default function Viewer({ group }: { group: THREE.Group }) {
  const box = useRef<HTMLDivElement>(null);
  const [warning, warn] = useState("");
  const info = React.useMemo(() => inspect(group), [group]);
  useEffect(() => {
    const node = box.current!;
    let renderer: THREE.WebGLRenderer;
    try {
      renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
    } catch {
      warn("此浏览器无法启用 WebGL，可下载后查看。");
      return;
    }
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    node.appendChild(renderer.domElement);
    const scene = new THREE.Scene();
    scene.add(group);
    const key = new THREE.DirectionalLight(0xfff8ef, 2.15);
    key.position.set(4, 8, 6);
    scene.add(key, new THREE.HemisphereLight(0xffffff, 0xffeee0, 1.9));
    const sphere = new THREE.Box3()
      .setFromObject(group, true)
      .getBoundingSphere(new THREE.Sphere());
    const camera = new THREE.PerspectiveCamera(
      36,
      1,
      sphere.radius / 100,
      sphere.radius * 100,
    );
    const controls = new OrbitControls(camera, renderer.domElement);
    controls.target.copy(sphere.center);
    camera.position
      .copy(sphere.center)
      .addScaledVector(
        new THREE.Vector3(0.46, 0.94, 1).normalize(),
        sphere.radius * 3.8,
      );
    controls.update();
    function render() {
      renderer.render(scene, camera);
    }
    controls.addEventListener("change", render);
    const observer = new ResizeObserver(() => {
      if (!node.clientWidth || !node.clientHeight) return;
      camera.aspect = node.clientWidth / node.clientHeight;
      camera.zoom = Math.min(1, camera.aspect);
      camera.updateProjectionMatrix();
      renderer.setSize(node.clientWidth, node.clientHeight);
      render();
    });
    observer.observe(node);
    return () => {
      observer.disconnect();
      controls.dispose();
      renderer.dispose();
      renderer.domElement.remove();
    };
  }, [group]);
  return (
    <>
      <div ref={box} className="viewer">
        {warning}
      </div>
      <p>
        {info.size} mm · {info.parts} 个网格 · {info.triangles.toLocaleString()}{" "}
        面
      </p>
      <small>
        {info.check}。检查按单个网格进行，壁厚、连接和可制造性需工厂复核。
      </small>
    </>
  );
}
