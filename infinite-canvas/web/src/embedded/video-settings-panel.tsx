import { InputNumber, Select } from "antd";
import { useTranslation } from "react-i18next";
import { allowedVideoValue, videoRatio, videoResolution, type VideoParameter } from "./video-model";
import { VideoSettingsPanel as DefaultSettings, type VideoSettingsPanelProps } from "../components/video-settings-panel";

export function VideoSettingsPanel(props: VideoSettingsPanelProps) {
    const { config, capability, onConfigChange } = props;
    const { t } = useTranslation();
    if (capability?.source !== "model") return <DefaultSettings {...props} />;
    const operation = capability.configuration?.operations.generate;
    if (!operation) return null;
    const fields = operation.parameters ?? {};
    const controls = [
        { field: "duration", setting: "videoSeconds", value: Number(config.videoSeconds), label: t("settingsPanels.video.seconds") },
        { field: "resolution", setting: "vquality", value: videoResolution(config.vquality), label: t("settingsPanels.video.resolution") },
        { field: "aspect_ratio", setting: "size", value: videoRatio(config.size), label: t("settingsPanels.video.ratio") },
        { field: "generate_audio", setting: "videoGenerateAudio", value: config.videoGenerateAudio !== "false", label: t("settingsPanels.video.generateAudio") },
        { field: "watermark", setting: "videoWatermark", value: config.videoWatermark === "true", label: t("settingsPanels.video.watermark") },
    ] as const;
    const canUseFrames = !!operation.inputs?.first_frame;
    const canUseReferences = !!(operation.inputs?.reference_image || operation.inputs?.input_reference);
    return (
        <div className={props.className ?? "w-[320px] space-y-3"} onMouseDown={(event) => event.stopPropagation()}>
            {props.showTitle !== false && <div className="text-lg font-semibold">{t("settingsPanels.video.title")}</div>}
            <div className="grid grid-cols-2 gap-3">
                {controls.map(({ field, setting, value, label }) => {
                    const parameter: VideoParameter | undefined = fields[field];
                    if (!parameter) return null;
                    const selected = allowedVideoValue(parameter, value);
                    return <label key={field} className="block min-w-0 space-y-1">
                        <span className="text-sm">{label}</span>
                        {parameter.range ? (
                            <InputNumber className="!w-full" aria-label={label} value={Number(selected)} min={parameter.range.min} max={parameter.range.max} step={parameter.range.step || 1} precision={0} onChange={(next) => {
                                if (next !== null) onConfigChange(setting, String(next));
                            }} />
                        ) : (
                            <Select className="w-full" aria-label={label} value={String(selected)} options={parameter.values?.map((option) => ({
                                value: String(option),
                                label: typeof option === "boolean" ? t(option ? "common.yes" : "common.no", { defaultValue: String(option) }) : String(option),
                            }))} onChange={(next) => onConfigChange(setting, next)} />
                        )}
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
