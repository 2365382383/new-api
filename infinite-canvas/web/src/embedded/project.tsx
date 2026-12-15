import { useEffect, useState } from "react";
import { Button, Spin } from "antd";
import { useParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import CanvasProjectPage from "../pages/canvas/project";
import { useCanvasStore } from "../stores/canvas/use-canvas-store";
import { loadCanvasProject } from "./storage";
import "./messages";

export default function ProjectRoute() {
  const { id = "" } = useParams();
  return <ProjectPage key={id} id={id} />;
}

function ProjectPage({ id }: { id: string }) {
  const { t } = useTranslation();
  const [attempt, setAttempt] = useState(0);
  const [status, setStatus] = useState<"loading" | "ready" | "failed">("loading");
  useEffect(() => {
    let current = true;
    const project = useCanvasStore.getState().projects.find((item) => item.id === id);
    if (project && !project.embeddedSummary) {
      setStatus("ready");
      return;
    }
    void loadCanvasProject(id).then(
      (document) => {
        if (!current) return;
        useCanvasStore.setState((store) => ({
          projects: store.projects.some((item) => item.id === id)
            ? store.projects.map((item) => (item.id === id ? document : item))
            : [document, ...store.projects],
        }));
        setStatus("ready");
      },
      () => {
        if (current) setStatus("failed");
      },
    );
    return () => {
      current = false;
    };
  }, [id, attempt]);
  if (status === "ready") return <CanvasProjectPage />;
  if (status === "failed") {
    return (
      <div role="alert" className="flex h-full flex-col items-center justify-center gap-3">
        <p>{t("embedded.projectLoadFailed")}</p>
        <Button onClick={() => { setStatus("loading"); setAttempt((value) => value + 1); }}>{t("embedded.retry")}</Button>
      </div>
    );
  }
  return (
    <div role="status" className="flex h-full items-center justify-center gap-2">
      <Spin />
      <span>{t("embedded.loading")}</span>
    </div>
  );
}
