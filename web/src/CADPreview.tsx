import React, { useEffect, useState } from "react";
import { Group } from "three";
import { assemble, dispose } from "./geometry";
import { Design } from "./model";
import Viewer from "./Viewer";

export default function CADPreview({
  url,
  design,
}: {
  url: string;
  design: Design;
}) {
  const [body, set] = useState<Group>();
  const [error, fail] = useState(false);
  useEffect(() => {
    let active = true,
      model: Group | undefined;
    assemble(url + "/stl", design)
      .then((g) => {
        if (!active) return dispose(g);
        model = g;
        set(g);
      })
      .catch(() => {
        if (active) fail(true);
      });
    return () => {
      active = false;
      if (model) dispose(model);
    };
  }, [url, design]);
  return (
    <>
      {body ? (
        <Viewer group={body} />
      ) : (
        <small>
          {error ? "无法加载预览，可下载 STEP 核对。" : "正在加载实体…"}
        </small>
      )}
      <a href={url + "/step"} download>
        下载草稿 STEP
      </a>
    </>
  );
}
