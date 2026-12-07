package service

import (
	"cmp"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	imagedto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/imagecapability"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

type CanvasModelOption struct {
	Name              string                           `json:"name"`
	Group             string                           `json:"group"`
	Capability        string                           `json:"capability"`
	ImageCapabilities *imagedto.ImageModelCapabilities `json:"image_capabilities,omitempty"`
	VideoAdapter      string                           `json:"video_adapter,omitempty"`
}

// These three group types are the media lanes configured in the model catalog.
// Their membership is authoritative for the canvas media selectors; a media
// group does not need a second endpoint or model metadata declaration.
var canvasMediaGroupTypes = map[string]string{
	"图片": "image",
	"视频": "video",
	"音频": "audio",
}

// DefaultImageCapabilities is the OpenAI-compatible fallback used when a
// caller has no channel-specific image capability. Cataloged image options
// normally receive their protocol capability from CanvasModelCatalog.
func DefaultImageCapabilities() *imagedto.ImageModelCapabilities {
	capabilities := imagedto.ImageCapabilitiesFrom(imagecapability.DefaultCapability())
	return &capabilities
}

func canvasVideoAdapter(ability model.AbilityWithChannel, generation *jsplugin.RoutingGeneration) string {
	if ability.ChannelType == constant.ChannelTypeDoubaoVideo || ability.ChannelType == constant.ChannelTypeVolcEngine {
		return "doubao"
	}
	if ability.ChannelType == constant.ChannelTypeSora {
		return "sora"
	}
	settings := dto.ChannelSettings{}
	if ability.ChannelSetting != "" && common.UnmarshalJsonStr(ability.ChannelSetting, &settings) != nil {
		return "unsupported"
	}
	upstream, _, err := common.ResolveModelMapping(ability.Model, ability.ChannelModelMapping)
	if err != nil {
		return "unsupported"
	}
	declared, ok := generation.CanonicalModel(ability.Model)
	if !ok {
		declared, _ = generation.CanonicalModel(upstream)
	}
	for _, candidate := range generation.LookupEndpointCandidates("POST", "/v1/videos", declared) {
		if candidate.Plugin == nil {
			continue
		}
		plugin := candidate.Plugin.Meta
		eligible := ability.ChannelType == constant.ChannelTypeTaskPlugin && settings.TaskPluginKey == plugin.Key ||
			ability.ChannelType == constant.ChannelTypeNewAPI && slices.Contains(settings.TaskPluginBindings(), plugin.Key) ||
			ability.ChannelType != constant.ChannelTypeTaskPlugin && ability.ChannelType != constant.ChannelTypeNewAPI && slices.Contains(plugin.ChannelTypes, ability.ChannelType)
		if eligible && (plugin.Key == "sora" || plugin.Key == "doubao") {
			return plugin.Key
		}
	}
	return "openai"
}

func canvasGroupAllowsCapability(group, capability string) bool {
	return group != "auto" || capability == "text"
}

// CanvasModelAvailable checks the requested model within an already authorized
// group, without resolving metadata for the whole catalog.
func CanvasModelAvailable(userGroup, group, modelName, capability string) (bool, error) {
	if !canvasGroupAllowsCapability(group, capability) {
		return false, nil
	}
	groups := []string{group}
	if group == "auto" {
		groups = GetUserAutoGroup(userGroup)
	}
	definitions, assignments := ratio_setting.GetGroupTypeOptionsCopy()
	groups = slices.DeleteFunc(groups, func(name string) bool {
		return canvasMediaCapabilityForGroup(name, definitions, assignments) != capability
	})
	return model.HasEnabledAbilityWithChannel(modelName, groups)
}

// CanvasModelCatalog exposes Auto only for text.
func CanvasModelCatalog(userGroup string) ([]CanvasModelOption, error) {
	return buildGroupModelCatalog(userGroup, false)
}

// A group mapped to 图片, 视频, or 音频 assigns that capability to every
// enabled model. Other groups are text groups.
func buildGroupModelCatalog(userGroup string, allowAutoMedia bool) ([]CanvasModelOption, error) {
	options := []CanvasModelOption{}
	groups := GetUserUsableGroups(userGroup)
	groupNames := make([]string, 0, len(groups))
	for group := range groups {
		groupNames = append(groupNames, group)
	}
	slices.Sort(groupNames)
	queryGroups := []string{}
	for _, group := range groupNames {
		if group == "auto" {
			queryGroups = append(queryGroups, GetUserAutoGroup(userGroup)...)
		} else {
			queryGroups = append(queryGroups, group)
		}
	}
	abilities, err := model.GetEnabledAbilitiesWithChannelsByGroups(queryGroups)
	if err != nil {
		return nil, err
	}
	modelNames := make([]string, 0, len(abilities))
	seenModelNames := make(map[string]struct{}, len(abilities))
	for _, ability := range abilities {
		if _, seen := seenModelNames[ability.Model]; seen {
			continue
		}
		seenModelNames[ability.Model] = struct{}{}
		modelNames = append(modelNames, ability.Model)
	}
	metadataByName, err := model.GetResolvedModelMetadata(modelNames)
	if err != nil {
		return nil, err
	}
	groupTypeDefinitions, groupTypeAssignments := ratio_setting.GetGroupTypeOptionsCopy()
	generation := jsplugin.DefaultRegistry.Generation()
	imageCapabilities := map[string]imagecapability.Capability{}
	for _, group := range groupNames {
		queryGroups := []string{group}
		if group == "auto" {
			queryGroups = GetUserAutoGroup(userGroup)
		}
		seen := map[string]bool{}
		videoAdapters := map[string]string{}
		for _, ability := range abilities {
			if !slices.Contains(queryGroups, ability.Group) {
				continue
			}
			capability := canvasMediaCapabilityForGroup(ability.Group, groupTypeDefinitions, groupTypeAssignments)
			if !allowAutoMedia && !canvasGroupAllowsCapability(group, capability) {
				continue
			}
			if capability == "image" {
				imageKey := group + "\x00" + ability.Model
				channelCapability, err := model.ImageCapabilityForModel(metadataByName[ability.Model], ability.ChannelType)
				if err != nil {
					return nil, err
				}
				if current, ok := imageCapabilities[imageKey]; ok {
					imageCapabilities[imageKey] = imagecapability.Intersect(current, channelCapability)
				} else {
					imageCapabilities[imageKey] = channelCapability
				}
			}
			if capability == "video" {
				adapter := canvasVideoAdapter(ability, generation)
				if current, ok := videoAdapters[ability.Model]; ok && current != adapter {
					adapter = "unsupported"
				}
				videoAdapters[ability.Model] = adapter
			}
			key := ability.Model + "\x00" + capability
			if !seen[key] {
				options = append(options, CanvasModelOption{Name: ability.Model, Group: group, Capability: capability})
				seen[key] = true
			}
		}
		for i := range options {
			if options[i].Group == group && options[i].Capability == "video" {
				options[i].VideoAdapter = videoAdapters[options[i].Name]
			}
		}
	}
	for i := range options {
		if options[i].Capability != "image" {
			continue
		}
		capability, ok := imageCapabilities[options[i].Group+"\x00"+options[i].Name]
		if !ok {
			continue
		}
		converted := imagedto.ImageCapabilitiesFrom(capability)
		options[i].ImageCapabilities = &converted
	}
	slices.SortFunc(options, func(a, b CanvasModelOption) int {
		if a.Group != b.Group {
			return cmp.Compare(a.Group, b.Group)
		}
		if a.Capability != b.Capability {
			return cmp.Compare(a.Capability, b.Capability)
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return options, nil
}

func canvasMediaCapabilityForGroup(group string, definitions map[string]ratio_setting.GroupTypeInfo, assignments map[string]string) string {
	if capability := canvasMediaGroupTypes[definitions[assignments[group]].Name]; capability != "" {
		return capability
	}
	return "text"
}
