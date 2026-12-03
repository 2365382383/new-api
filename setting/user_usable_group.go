package setting

import (
	"encoding/json"
	"fmt"
	"maps"
	"sync"

	"github.com/QuantumNous/new-api/common"
)

// The default descriptions are English source keys that the web console
// translates; descriptions an administrator saves are shown as written.
var userUsableGroups = map[string]string{
	"default": "Default group",
	"vip":     "VIP group",
}
var userUsableGroupsMutex sync.RWMutex

// A nil visibility map means the installation still uses the legacy format,
// where membership of userUsableGroups controls default visibility.
var groupPublic map[string]bool

// UpdateGroupAccessSnapshot publishes descriptions and visibility together so
// a reload cannot briefly expose private descriptions as public groups.
func UpdateGroupAccessSnapshot(descriptionsJSON string, publicJSON *string) error {
	var descriptions map[string]string
	if err := common.UnmarshalJsonStr(descriptionsJSON, &descriptions); err != nil {
		return err
	}
	if descriptions == nil {
		descriptions = map[string]string{}
	}
	var visibility map[string]bool
	if publicJSON != nil {
		if err := common.UnmarshalJsonStr(*publicJSON, &visibility); err != nil || visibility == nil {
			return fmt.Errorf("invalid group public visibility")
		}
	}
	userUsableGroupsMutex.Lock()
	defer userUsableGroupsMutex.Unlock()
	userUsableGroups = descriptions
	groupPublic = visibility
	return nil
}

// GetPublicUserUsableGroupsCopy returns the public projection. Description
// contents never determine visibility once the explicit map is configured.
func GetPublicUserUsableGroupsCopy() map[string]string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()
	result := make(map[string]string)
	if groupPublic == nil {
		maps.Copy(result, userUsableGroups)
		return result
	}
	for name, public := range groupPublic {
		if public {
			result[name] = userUsableGroups[name]
		}
	}
	return result
}

// GroupAccessSnapshotJSON returns nil visibility for legacy installations.
func GroupAccessSnapshotJSON() (string, *string) {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()
	descriptions, _ := common.Marshal(userUsableGroups)
	if groupPublic == nil {
		return string(descriptions), nil
	}
	public, _ := common.Marshal(groupPublic)
	value := string(public)
	return string(descriptions), &value
}

func GetUserUsableGroupsCopy() map[string]string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()

	copyUserUsableGroups := make(map[string]string)
	maps.Copy(copyUserUsableGroups, userUsableGroups)
	return copyUserUsableGroups
}

func UserUsableGroups2JSONString() string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()

	jsonBytes, err := json.Marshal(userUsableGroups)
	if err != nil {
		common.SysLog(common.LogText("error marshalling user groups: %s", err.Error()))
	}
	return string(jsonBytes)
}

func UpdateUserUsableGroupsByJSONString(jsonStr string) error {
	userUsableGroupsMutex.Lock()
	defer userUsableGroupsMutex.Unlock()

	userUsableGroups = make(map[string]string)
	return json.Unmarshal([]byte(jsonStr), &userUsableGroups)
}

func GetUsableGroupDescription(groupName string) string {
	userUsableGroupsMutex.RLock()
	defer userUsableGroupsMutex.RUnlock()

	if desc, ok := userUsableGroups[groupName]; ok {
		return desc
	}
	return groupName
}
