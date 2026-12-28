import { InputNumber, Select } from "antd";
import { useTranslation } from "react-i18next";
import { declaredVideoValue, videoParameterValues, videoSettingsParameters } from "./video-model";
import { VideoSettingsPanel as DefaultSettings, type VideoSettingsPanelProps } from "../components/video-settings-panel";

export function VideoSettingsPanel(props: VideoSettingsPanelProps) {
    const { config, capability, capabilityLoading, capabilityFailed, onConfigChange } = props;
    const { t } = useTranslation();
    if (capabilityLoading) return <p role="status" className="text-sm">{t("videoWorkbench.capabilityLoading")}</p>;
    if (capabilityFailed || capability?.source === "invalid") {
        return <p role="status" className="text-sm">{t("videoWorkbench.capabilityLookupFailed")}</p>;
    }
    if (capability?.source !== "model") return <DefaultSettings {...props} />;
    const operation = capability.configuration?.operations.generate;
    if (!operation) return <p role="status" className="text-sm">{t("videoWorkbench.generationUnsupported")}</p>;
    const fields = operation.parameters ?? {};
    const values = videoParameterValues(config);
    const canUseFrames = !!operation.inputs?.first_frame;
    const canUseReferences = !!(operation.inputs?.reference_image || operation.inputs?.input_reference);
    return (
        <div className={props.className ?? "w-[320px] space-y-3"} onMouseDown={(event) => event.stopPropagation()}>
            {props.showTitle !== false && <div className="text-lg font-semibold">{t("settingsPanels.video.title")}</div>}
            <div className="grid grid-cols-2 gap-3">
                {videoSettingsParameters.map(({ field, setting, label }) => {
                    const parameter = fields[field];
                    if (!parameter) return null;
                    const selected = declaredVideoValue(parameter, values[field]);
                    return <label key={field} className="block min-w-0 space-y-1">
                        <span className="flex items-baseline justify-between gap-2 text-sm">
                            {t(label)}
                            {parameter.range && <span className="text-xs opacity-70">{parameter.range.min}–{parameter.range.max}</span>}
                        </span>
                        {parameter.range ? (
                            <InputNumber className="!w-full" aria-label={t(label)} status={selected === undefined ? "error" : undefined} value={typeof selected === "number" ? selected : null}
                                placeholder={`${parameter.range.min}–${parameter.range.max}`} min={parameter.range.min} max={parameter.range.max} step={parameter.range.step || 1} precision={0} onChange={(next) => {
                                if (next !== null) onConfigChange(setting, String(next));
                            }} />
                        ) : (
                            <Select className="w-full" aria-label={t(label)} status={selected === undefined ? "error" : undefined} value={selected === undefined ? null : String(selected)} options={parameter.values?.map((option) => ({
                                value: String(option),
                                label: typeof option === "boolean" ? t(option ? "common.yes" : "common.no", { defaultValue: String(option) }) : String(option),
                            }))} onChange={(next) => onConfigChange(setting, next)} />
                        )}
                        {selected === undefined && <span className="block text-xs" role="status">{t("videoWorkbench.reselectParameter", { parameter: t(label) })}</span>}
                    </label>;
                })}
                {canUseFrames && canUseReferences && (
                    <label className="block min-w-0 space-y-1">
                        <span className="text-sm">{t("settingsPanels.video.mode")}</span>
                        <Select className="w-full" aria-label={t("settingsPanels.video.mode")} value={config.videoMode === "reference" ? "reference" : "frames"} options={[
                            { value: "frames", label: t("settingsPanels.video.modes.frames") },
                            { value: "reference", label: t("settingsPanels.video.modes.reference") },
                        ]} onChange={(mode) => onConfigChange("videoMode", mode)} />
                    </label>
                )}
            </div>
        </div>
    );
}
