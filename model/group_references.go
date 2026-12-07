package model

import (
	"encoding/json"
	"maps"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/request_plugin_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	groupRenameHistoryOptionKey = "internal.group_rename_history"
	groupRatioConfigOptionKey   = "group_ratio_setting.group_ratio"
)

// Group reference writers and RenameGroup take this lock before reading or
// writing reference rows. The insert also starts a write transaction on SQLite.
func lockGroupReferences(tx *gorm.DB) (map[string]string, error) {
	option := Option{Key: groupRenameHistoryOptionKey, Value: "{}"}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&option).Error; err != nil {
		return nil, err
	}
	if err := lockForUpdate(tx).Take(&option).Error; err != nil {
		return nil, err
	}
	history := make(map[string]string)
	if err := common.UnmarshalJsonStr(option.Value, &history); err != nil {
		return nil, err
	}
	if history == nil {
		history = make(map[string]string)
	}
	return history, nil
}

// CheckGroupReferences locks group assignments through the enclosing transaction
// and rejects an old name submitted from a stale view of the group settings.
func CheckGroupReferences(tx *gorm.DB, groups ...string) error {
	hasNamedGroup := false
	for _, group := range groups {
		group = strings.TrimSpace(group)
		if group != "" && group != "default" && group != "auto" {
			hasNamedGroup = true
			break
		}
	}
	if !hasNamedGroup {
		return nil
	}
	history, err := lockGroupReferences(tx)
	if err != nil {
		return err
	}
	return checkRenamedGroupReferences(tx, history, groups)
}

func checkRenamedGroupReferences(tx *gorm.DB, history map[string]string, groups []string) error {
	var renamedGroups []string
	for _, group := range groups {
		group = strings.TrimSpace(group)
		if _, renamed := history[group]; renamed {
			renamedGroups = append(renamedGroups, group)
		}
	}
	if len(renamedGroups) == 0 {
		return nil
	}

	// A name may be explicitly put back into the group catalog.
	var ratios []Option
	if err := lockForUpdate(tx).Where(clause.IN{Column: clause.Column{Name: "key"}, Values: []any{groupRatioOptionKey, groupRatioConfigOptionKey}}).
		Find(&ratios).Error; err != nil {
		return err
	}
	byKey := make(map[string]Option, len(ratios))
	for _, option := range ratios {
		byKey[option.Key] = option
	}
	key := groupRatioOptionKey
	if _, exists := byKey[key]; !exists {
		key = groupRatioConfigOptionKey
	}
	configured, err := decodeFloatMap(byKey, key, false)
	if err != nil {
		return err
	}
	for _, name := range renamedGroups {
		if _, exists := configured[name]; !exists {
			return common.NewMessage("Invalid input {{error}}", map[string]any{"error": name + " → " + history[name]})
		}
	}
	return nil
}

func isGroupOption(key string) bool {
	switch key {
	case groupRatioOptionKey, groupRatioConfigOptionKey, "UserUsableGroups", GroupPublicOptionKey,
		"TopupGroupRatio", "GroupGroupRatio", "group_ratio_setting.group_group_ratio",
		"group_ratio_setting.group_special_usable_group", "AutoGroups", "ModelRequestRateLimitGroup",
		RegistrationGroupPolicyOptionKey, operation_setting.AmountDiscountEligibleGroupsOptionKey, request_plugin_setting.InstancesOption:
		return true
	default:
		return false
	}
}

func groupsInOption(key, value string) ([]string, error) {
	switch key {
	case groupRatioOptionKey, groupRatioConfigOptionKey:
		// These options define group names themselves.
		return nil, nil
	case "AutoGroups", operation_setting.AmountDiscountEligibleGroupsOptionKey:
		return decodeAutoGroups(value)
	case RegistrationGroupPolicyOptionKey:
		var policy RegistrationGroupPolicy
		if err := common.UnmarshalJsonStr(value, &policy); err != nil {
			return nil, err
		}
		groups := []string{policy.DefaultGroup}
		for _, group := range policy.SourceOverrides {
			groups = append(groups, group)
		}
		return groups, nil
	case request_plugin_setting.InstancesOption:
		var instances []request_plugin_setting.Instance
		if err := common.UnmarshalJsonStr(value, &instances); err != nil {
			return nil, err
		}
		var groups []string
		for _, instance := range instances {
			groups = append(groups, instance.Groups...)
		}
		return groups, nil
	}

	var byGroup map[string]json.RawMessage
	if err := common.UnmarshalJsonStr(value, &byGroup); err != nil {
		return nil, err
	}
	groups := make([]string, 0, len(byGroup))
	for group, raw := range byGroup {
		groups = append(groups, group)
		switch key {
		case "GroupGroupRatio", "group_ratio_setting.group_group_ratio", "group_ratio_setting.group_special_usable_group":
			var targets map[string]json.RawMessage
			if err := common.Unmarshal(raw, &targets); err != nil {
				return nil, err
			}
			for target := range maps.Keys(targets) {
				if key == "group_ratio_setting.group_special_usable_group" && (strings.HasPrefix(target, "+:") || strings.HasPrefix(target, "-:")) {
					target = target[2:]
				}
				groups = append(groups, target)
			}
		}
	}
	return groups, nil
}
