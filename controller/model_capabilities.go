package controller

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

func GetRelayModelCapabilities(c *gin.Context) {
	group, err := getModelListGroups(c)
	if err != nil {
		modelCapabilityError(c, http.StatusServiceUnavailable, "capability_lookup_failed")
		return
	}
	effective := group.tokenGroup
	if effective == "" {
		effective = group.userGroup
	}
	name := strings.TrimSpace(c.Query("model"))
	if requested := c.Query("group"); requested != "" && requested != effective {
		modelCapabilityError(c, http.StatusNotFound, "model_not_found")
		return
	}
	policy := requestModelListPolicy(c)
	if policy.limited && !middleware.TokenModelLimitAllows(policy.models, name) ||
		!policy.acceptUnsetPrice && !helper.HasModelBillingConfig(name) && !helper.HasModelBillingConfig(ratio_setting.RoutingMatchModelName(name)) {
		modelCapabilityError(c, http.StatusNotFound, "model_not_found")
		return
	}
	writeModelCapabilities(c, name, effective, group.ownerGroups)
}

func GetUserModelCapabilities(c *gin.Context) {
	user, err := model.GetUserCache(c.GetInt("id"))
	if err != nil {
		modelCapabilityError(c, http.StatusServiceUnavailable, "capability_lookup_failed")
		return
	}
	group := c.DefaultQuery("group", user.Group)
	if !service.GroupInUserUsableGroups(user.Group, group) {
		modelCapabilityError(c, http.StatusNotFound, "model_not_found")
		return
	}
	groups := []string{group}
	if group == "auto" {
		groups = service.GetUserAutoGroup(user.Group)
	}
	writeModelCapabilities(c, strings.TrimSpace(c.Query("model")), group, groups)
}

func writeModelCapabilities(c *gin.Context, name, group string, groups []string) {
	c.Header("Cache-Control", "private, no-store")
	if name == "" || len(name) > 255 {
		modelCapabilityError(c, http.StatusBadRequest, "invalid_model")
		return
	}
	available, err := model.HasEnabledAbilityWithChannel(name, groups)
	if normalized := ratio_setting.RoutingMatchModelName(name); err == nil && !available && normalized != name {
		available, err = model.HasEnabledAbilityWithChannel(normalized, groups)
	}
	if err != nil {
		modelCapabilityError(c, http.StatusServiceUnavailable, "capability_lookup_failed")
		return
	}
	if !available {
		modelCapabilityError(c, http.StatusNotFound, "model_not_found")
		return
	}
	metadata, err := service.ResolveCapabilityMetadata(name)
	if err != nil {
		modelCapabilityError(c, http.StatusServiceUnavailable, "capability_lookup_failed")
		return
	}
	answer := gin.H{}
	protocol := c.Query("protocol")
	switch protocol {
	case "", "openai_image", "openai_video":
	default:
		modelCapabilityError(c, http.StatusBadRequest, "invalid_protocol")
		return
	}
	if protocol != "openai_video" {
		image := gin.H{"source": "default"}
		switch capability, err := metadata.ConfiguredImageCapability(); {
		case err != nil:
			image["source"] = "invalid"
		case capability != nil:
			image["source"] = "model"
			image["configuration"] = capability
		}
		answer["image"] = image
	}
	if protocol != "openai_image" {
		video := gin.H{"source": "default", "request_format": "unified"}
		switch capability, err := metadata.ConfiguredVideoCapability(); {
		case err != nil:
			video["source"] = "invalid"
		case capability != nil:
			video["source"] = "model"
			video["configuration"] = capability
		}
		answer["video"] = video
	}
	c.JSON(http.StatusOK, gin.H{"version": 1, "model": name, "group": group, "capabilities": answer})
}

func modelCapabilityError(c *gin.Context, status int, code string) {
	c.Header("Cache-Control", "private, no-store")
	c.JSON(status, gin.H{"error": gin.H{"type": "model_capability_error", "code": code}})
}
