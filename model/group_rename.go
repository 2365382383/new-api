package model

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	groupRenameMutex      = make(chan struct{}, 1)
	ErrGroupRenameInvalid = errors.New("invalid group rename")
	ErrGroupRenameExists  = errors.New("target group already exists")
)

type GroupRenameRequest struct {
	OldName string `json:"old_name"`
	NewName string `json:"new_name"`
}

type groupRenameOption struct {
	Key   string
	Value string
}

func RenameGroup(request GroupRenameRequest) error {
	oldName := strings.TrimSpace(request.OldName)
	newName := strings.TrimSpace(request.NewName)
	if oldName == "" || newName == "" || oldName != request.OldName || newName != request.NewName || oldName == newName || strings.Contains(newName, ",") || utf8.RuneCountInString(newName) > 64 {
		return ErrGroupRenameInvalid
	}
	if strings.EqualFold(oldName, "auto") || strings.EqualFold(newName, "auto") || oldName == "default" {
		return fmt.Errorf("%w: default and auto groups cannot be renamed", ErrGroupRenameInvalid)
	}

	groupRenameMutex <- struct{}{}
	defer func() { <-groupRenameMutex }()

	// Discover candidates with ordinary reads. On MySQL, a locking scan on an
	// unindexed group column can lock unrelated billing and token rows.
	var tokens []Token
	if err := DB.Select("id", "key", "group", "auto_groups").
		Where(groupRenameMatch(commonGroupCol)+" OR auto_groups <> ''", oldName).
		Find(&tokens).Error; err != nil {
		return err
	}
	tokenIDs := make([]int, 0)
	for _, token := range tokens {
		groups, err := decodeAutoGroups(token.AutoGroups)
		if err != nil {
			if token.Group != oldName && !strings.Contains(token.AutoGroups, oldName) {
				continue
			}
			return fmt.Errorf("token %d has invalid auto groups: %w", token.Id, err)
		}
		if token.Group != oldName && !containsGroup(groups, oldName) {
			continue
		}
		tokenIDs = append(tokenIDs, token.Id)
		if err := fenceTokenMetadataCache(token.Key); err != nil {
			return fmt.Errorf("invalidate token cache: %w", err)
		}
	}

	var userIDs, planIDs, subscriptionIDs, channelIDs []int
	if err := DB.Model(&User{}).Where(groupRenameMatch(commonGroupCol), oldName).
		Pluck("id", &userIDs).Error; err != nil {
		return err
	}
	planColumns := []string{"upgrade_group", "downgrade_group", "applicable_group"}
	subscriptionColumns := append([]string{"prev_user_group"}, planColumns...)
	if err := findGroupRenameIDs(&SubscriptionPlan{}, planColumns, oldName, &planIDs); err != nil {
		return err
	}
	if err := findGroupRenameIDs(&UserSubscription{}, subscriptionColumns, oldName, &subscriptionIDs); err != nil {
		return err
	}
	if err := DB.Model(&Channel{}).Where(commonGroupCol+" LIKE ? ESCAPE '!'", likeContains(oldName)).
		Pluck("id", &channelIDs).Error; err != nil {
		return err
	}

	var changedOptions []groupRenameOption
	var affectedTokenKeys []string
	err := DB.Transaction(func(tx *gorm.DB) error {
		optionKeys := []string{
			"GroupRatio", "UserUsableGroups", GroupPublicOptionKey, "TopupGroupRatio",
			"GroupGroupRatio", "group_ratio_setting.group_type_map",
			"group_ratio_setting.group_special_usable_group", "AutoGroups",
			"ModelRequestRateLimitGroup", RegistrationGroupPolicyOptionKey,
			groupAccessBackupOptionKey,
		}
		var options []Option
		optionValues := make([]any, len(optionKeys))
		for index, key := range optionKeys {
			optionValues[index] = key
		}
		if err := lockForUpdate(tx).Where(clause.IN{Column: clause.Column{Name: "key"}, Values: optionValues}).Find(&options).Error; err != nil {
			return err
		}
		byKey := make(map[string]Option, len(options))
		for _, option := range options {
			byKey[option.Key] = option
		}
		groupRatio, err := decodeFloatMap(byKey, "GroupRatio", true)
		if err != nil {
			return err
		}
		if _, ok := groupRatio[oldName]; !ok {
			return fmt.Errorf("%w: group %q is not configured", ErrGroupRenameInvalid, oldName)
		}
		if _, ok := groupRatio[newName]; ok {
			return ErrGroupRenameExists
		}
		for _, key := range []string{"UserUsableGroups", GroupPublicOptionKey, "TopupGroupRatio", "group_ratio_setting.group_type_map"} {
			if optionHasKey(&byKey, key, oldName) && optionHasKey(&byKey, key, newName) {
				return fmt.Errorf("%w: option %s already contains %q", ErrGroupRenameExists, key, newName)
			}
		}

		renameMapKey(groupRatio, oldName, newName)
		if err := setRenamedOption(&byKey, "GroupRatio", groupRatio, &changedOptions); err != nil {
			return err
		}
		if err := renameStringMapOption(&byKey, "UserUsableGroups", oldName, newName, &changedOptions); err != nil {
			return err
		}
		if err := renameBoolMapOption(&byKey, GroupPublicOptionKey, oldName, newName, &changedOptions); err != nil {
			return err
		}
		if err := renameFloatMapOption(&byKey, "TopupGroupRatio", oldName, newName, &changedOptions); err != nil {
			return err
		}
		if err := renameNestedFloatMapOption(&byKey, "GroupGroupRatio", oldName, newName, &changedOptions); err != nil {
			return err
		}
		if err := renameStringMapOption(&byKey, "group_ratio_setting.group_type_map", oldName, newName, &changedOptions); err != nil {
			return err
		}
		if err := renameSpecialGroupOption(&byKey, oldName, newName, &changedOptions); err != nil {
			return err
		}
		if err := renameAutoGroupsOption(&byKey, oldName, newName, &changedOptions); err != nil {
			return err
		}
		if err := renameRateLimitOption(&byKey, oldName, newName, &changedOptions); err != nil {
			return err
		}
		if err := renameRegistrationPolicyOption(&byKey, oldName, newName, &changedOptions); err != nil {
			return err
		}
		if err := renameMigrationBackupOption(&byKey, oldName, newName, &changedOptions); err != nil {
			return err
		}
		for _, option := range changedOptions {
			if err := tx.Save(&Option{Key: option.Key, Value: option.Value}).Error; err != nil {
				return err
			}
		}

		if len(userIDs) > 0 {
			if err := tx.Model(&User{}).Where("id IN ?", userIDs).
				Where(groupRenameMatch(commonGroupCol), oldName).Update("group", newName).Error; err != nil {
				return err
			}
		}
		// The first equality uses the ability primary key. The exact comparison
		// rejects case variants on case-insensitive MySQL installations.
		if err := tx.Model(&Ability{}).Where(commonGroupCol+" = ?", oldName).
			Where(groupRenameMatch(commonGroupCol), oldName).Update("group", newName).Error; err != nil {
			return err
		}
		if err := updateGroupRenameReferences(tx, &SubscriptionPlan{}, planIDs, planColumns, oldName, newName); err != nil {
			return err
		}
		if err := updateGroupRenameReferences(tx, &UserSubscription{}, subscriptionIDs, subscriptionColumns, oldName, newName); err != nil {
			return err
		}

		var channels []Channel
		if len(channelIDs) > 0 {
			if err := lockForUpdate(tx).Select("id", "group").Where("id IN ?", channelIDs).
				Order("id").Find(&channels).Error; err != nil {
				return err
			}
		}
		for _, channel := range channels {
			groups, changed := renameCommaSeparatedGroup(channel.Group, oldName, newName)
			if !changed {
				continue
			}
			if err := tx.Model(&Channel{}).Where("id = ?", channel.Id).Update("group", groups).Error; err != nil {
				return err
			}
		}
		// Re-read the candidates under primary-key locks. A user may have
		// switched groups while the discovery query was running.
		var currentTokens []Token
		if len(tokenIDs) > 0 {
			if err := lockForUpdate(tx).Select("id", "key", "group", "auto_groups").
				Where("id IN ?", tokenIDs).Order("id").Find(&currentTokens).Error; err != nil {
				return err
			}
		}
		for _, token := range currentTokens {
			updates := map[string]any{}
			if token.Group == oldName {
				updates["group"] = newName
			}
			groups, err := decodeAutoGroups(token.AutoGroups)
			if err != nil {
				return fmt.Errorf("token %d has invalid auto groups: %w", token.Id, err)
			}
			if containsGroup(groups, oldName) && containsGroup(groups, newName) {
				return fmt.Errorf("%w: token %d auto groups already contain %q", ErrGroupRenameExists, token.Id, newName)
			}
			if groups, changed := renameGroupInList(groups, oldName, newName); changed {
				encoded, err := encodeAutoGroups(groups)
				if err != nil {
					return err
				}
				updates["auto_groups"] = encoded
			}
			if len(updates) == 0 {
				continue
			}
			if err := tx.Model(&token).Updates(updates).Error; err != nil {
				return err
			}
			affectedTokenKeys = append(affectedTokenKeys, token.Key)
		}

		return nil
	})
	if err != nil {
		return err
	}

	entries := make([]optionMapEntry, 0, len(changedOptions))
	for _, option := range changedOptions {
		entries = append(entries, optionMapEntry{key: option.Key, value: option.Value})
	}
	// The database write has committed. Record cache errors while still
	// refreshing the other views and publishing the change to other nodes.
	var refreshErr error
	refreshErr = errors.Join(refreshErr, updateOptionMapBatch(entries))
	for _, key := range affectedTokenKeys {
		refreshErr = errors.Join(refreshErr, fenceTokenMetadataCache(key))
	}
	for _, userID := range userIDs {
		refreshErr = errors.Join(refreshErr, invalidateUserCache(userID))
	}
	if len(planIDs) > 0 {
		refreshErr = errors.Join(refreshErr, PurgeSubscriptionPlanCache())
	}
	InitChannelCache()
	BumpSyncTopic(SyncTopicOptions)
	BumpSyncTopic(SyncTopicChannels)
	if len(planIDs) > 0 {
		BumpSyncTopic(SyncTopicSubscriptionPlans)
	}
	if refreshErr != nil {
		return fmt.Errorf("group renamed in database, but cache refresh failed: %w", refreshErr)
	}

	return nil
}

func findGroupRenameIDs(model any, columns []string, oldName string, ids *[]int) error {
	conditions := make([]string, 0, len(columns))
	values := make([]any, 0, len(columns))
	for _, column := range columns {
		conditions = append(conditions, groupRenameMatch(column))
		values = append(values, oldName)
	}
	return DB.Model(model).Where(strings.Join(conditions, " OR "), values...).Pluck("id", ids).Error
}

func updateGroupRenameReferences(tx *gorm.DB, model any, ids []int, columns []string, oldName, newName string) error {
	if len(ids) == 0 {
		return nil
	}
	for _, column := range columns {
		if err := tx.Model(model).Where("id IN ?", ids).
			Where(groupRenameMatch(column), oldName).Update(column, newName).Error; err != nil {
			return err
		}
	}
	return nil
}

func renameMigrationBackupOption(options *map[string]Option, oldName, newName string, changed *[]groupRenameOption) error {
	key := groupAccessBackupOptionKey
	raw, exists := decodeOption(options, key)
	if !exists || strings.TrimSpace(raw) == "" {
		return nil
	}
	var backup map[string]string
	if err := common.UnmarshalJsonStr(raw, &backup); err != nil || backup == nil {
		return fmt.Errorf("invalid option %s", key)
	}
	if descriptionsRaw := backup["UserUsableGroups"]; descriptionsRaw != "" {
		var descriptions map[string]string
		if err := common.UnmarshalJsonStr(descriptionsRaw, &descriptions); err != nil || descriptions == nil {
			return fmt.Errorf("invalid option %s UserUsableGroups", key)
		}
		renameMapKey(descriptions, oldName, newName)
		encoded, err := common.Marshal(descriptions)
		if err != nil {
			return err
		}
		backup["UserUsableGroups"] = string(encoded)
	}
	return setRenamedOption(options, key, backup, changed)
}

func decodeAutoGroups(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var groups []string
	if err := common.UnmarshalJsonStr(raw, &groups); err != nil {
		return nil, err
	}
	return groups, nil
}

func encodeAutoGroups(groups []string) (string, error) {
	if len(groups) == 0 {
		return "", nil
	}
	encoded, err := common.Marshal(groups)
	return string(encoded), err
}

func renameGroupInList(groups []string, oldName, newName string) ([]string, bool) {
	changed := false
	for index, group := range groups {
		if group == oldName {
			groups[index] = newName
			changed = true
		}
	}
	return groups, changed
}

func containsGroup(groups []string, name string) bool {
	for _, group := range groups {
		if group == name {
			return true
		}
	}
	return false
}

// MySQL commonly uses a case- and accent-insensitive collation for group names.
func groupRenameMatch(column string) string {
	if common.UsingMainDatabase(common.DatabaseTypeMySQL) {
		return "CAST(" + column + " AS BINARY) = CAST(? AS BINARY)"
	}
	return column + " = ?"
}

func likeContains(value string) string {
	value = strings.ReplaceAll(value, "!", "!!")
	value = strings.ReplaceAll(value, "%", "!%")
	value = strings.ReplaceAll(value, "_", "!_")
	return "%" + value + "%"
}

func renameCommaSeparatedGroup(raw, oldName, newName string) (string, bool) {
	parts := strings.Split(raw, ",")
	changed := false
	for index, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == oldName {
			parts[index] = newName
			changed = true
		}
	}
	return strings.Join(parts, ","), changed
}

func optionHasKey(options *map[string]Option, key, name string) bool {
	option, ok := (*options)[key]
	if !ok {
		return false
	}
	var values map[string]any
	if common.UnmarshalJsonStr(option.Value, &values) != nil {
		return false
	}
	_, ok = values[name]
	return ok
}

func decodeOption(options *map[string]Option, key string) (string, bool) {
	option, ok := (*options)[key]
	if !ok {
		return "", false
	}
	return option.Value, true
}

func decodeFloatMap(options map[string]Option, key string, required bool) (map[string]float64, error) {
	raw, ok := decodeOption(&options, key)
	if !ok {
		if required {
			return nil, fmt.Errorf("option %s is missing", key)
		}
		return nil, nil
	}
	values := make(map[string]float64)
	if err := common.UnmarshalJsonStr(raw, &values); err != nil || values == nil {
		return nil, fmt.Errorf("invalid option %s", key)
	}
	return values, nil
}

func decodeStringMapOption(options map[string]Option, key string) (map[string]string, bool, error) {
	raw, ok := decodeOption(&options, key)
	if !ok {
		return nil, false, nil
	}
	values := make(map[string]string)
	if err := common.UnmarshalJsonStr(raw, &values); err != nil || values == nil {
		return nil, true, fmt.Errorf("invalid option %s", key)
	}
	return values, true, nil
}

func setRenamedOption(options *map[string]Option, key string, value any, changed *[]groupRenameOption) error {
	raw, err := common.Marshal(value)
	if err != nil {
		return err
	}
	if option, ok := (*options)[key]; ok {
		option.Value = string(raw)
		(*options)[key] = option
		*changed = append(*changed, groupRenameOption{Key: key, Value: string(raw)})
	}
	return nil
}

func renameMapKey[T any](values map[string]T, oldName, newName string) {
	if value, ok := values[oldName]; ok {
		delete(values, oldName)
		values[newName] = value
	}
}

func renameStringMapOption(options *map[string]Option, key, oldName, newName string, changed *[]groupRenameOption) error {
	values, exists, err := decodeStringMapOption(*options, key)
	if err != nil || !exists {
		return err
	}
	if _, exists := values[oldName]; !exists {
		return nil
	}
	renameMapKey(values, oldName, newName)
	return setRenamedOption(options, key, values, changed)
}

func renameBoolMapOption(options *map[string]Option, key, oldName, newName string, changed *[]groupRenameOption) error {
	raw, exists := decodeOption(options, key)
	if !exists {
		return nil
	}
	values := make(map[string]bool)
	if err := common.UnmarshalJsonStr(raw, &values); err != nil || values == nil {
		return fmt.Errorf("invalid option %s", key)
	}
	if _, exists := values[oldName]; !exists {
		return nil
	}
	renameMapKey(values, oldName, newName)
	return setRenamedOption(options, key, values, changed)
}

func renameFloatMapOption(options *map[string]Option, key, oldName, newName string, changed *[]groupRenameOption) error {
	values, err := decodeFloatMap(*options, key, false)
	if err != nil || values == nil {
		return err
	}
	renameMapKey(values, oldName, newName)
	return setRenamedOption(options, key, values, changed)
}

func renameNestedFloatMapOption(options *map[string]Option, key, oldName, newName string, changed *[]groupRenameOption) error {
	raw, exists := decodeOption(options, key)
	if !exists {
		return nil
	}
	values := make(map[string]map[string]float64)
	if err := common.UnmarshalJsonStr(raw, &values); err != nil || values == nil {
		return fmt.Errorf("invalid option %s", key)
	}
	for userGroup, ratios := range values {
		if _, exists := ratios[oldName]; exists {
			if _, collision := ratios[newName]; collision {
				return fmt.Errorf("%w: option %s contains both %q and %q", ErrGroupRenameExists, key, oldName, newName)
			}
			renameMapKey(ratios, oldName, newName)
			values[userGroup] = ratios
		}
	}
	if _, exists := values[oldName]; exists {
		if _, collision := values[newName]; collision {
			return fmt.Errorf("%w: option %s contains both user groups %q and %q", ErrGroupRenameExists, key, oldName, newName)
		}
		renameMapKey(values, oldName, newName)
	}
	return setRenamedOption(options, key, values, changed)
}

func renameSpecialGroupOption(options *map[string]Option, oldName, newName string, changed *[]groupRenameOption) error {
	key := "group_ratio_setting.group_special_usable_group"
	raw, exists := decodeOption(options, key)
	if !exists {
		return nil
	}
	values := make(map[string]map[string]string)
	if err := common.UnmarshalJsonStr(raw, &values); err != nil || values == nil {
		return fmt.Errorf("invalid option %s", key)
	}
	for userGroup, rules := range values {
		for rule, description := range rules {
			for _, prefix := range []string{"+:", "-:"} {
				if rule == prefix+oldName {
					if _, collision := rules[prefix+newName]; collision {
						return fmt.Errorf("%w: option %s contains both %q and %q", ErrGroupRenameExists, key, rule, prefix+newName)
					}
					delete(rules, rule)
					rules[prefix+newName] = description
				}
			}
		}
		if userGroup == oldName {
			if _, collision := values[newName]; collision {
				return fmt.Errorf("%w: option %s contains both user groups %q and %q", ErrGroupRenameExists, key, oldName, newName)
			}
			values[newName] = rules
			delete(values, oldName)
		}
	}
	return setRenamedOption(options, key, values, changed)
}

func renameAutoGroupsOption(options *map[string]Option, oldName, newName string, changed *[]groupRenameOption) error {
	key := "AutoGroups"
	raw, exists := decodeOption(options, key)
	if !exists {
		return nil
	}
	groups, err := decodeAutoGroups(raw)
	if err != nil {
		return fmt.Errorf("invalid option %s", key)
	}
	if containsGroup(groups, oldName) && containsGroup(groups, newName) {
		return fmt.Errorf("%w: option %s already contains %q", ErrGroupRenameExists, key, newName)
	}
	groups, _ = renameGroupInList(groups, oldName, newName)
	return setRenamedOption(options, key, groups, changed)
}

func renameRateLimitOption(options *map[string]Option, oldName, newName string, changed *[]groupRenameOption) error {
	key := "ModelRequestRateLimitGroup"
	raw, exists := decodeOption(options, key)
	if !exists {
		return nil
	}
	values := make(map[string][2]int)
	if err := common.UnmarshalJsonStr(raw, &values); err != nil || values == nil {
		return fmt.Errorf("invalid option %s", key)
	}
	if _, oldExists := values[oldName]; oldExists {
		if _, newExists := values[newName]; newExists {
			return fmt.Errorf("%w: option %s already contains %q", ErrGroupRenameExists, key, newName)
		}
	}
	renameMapKey(values, oldName, newName)
	return setRenamedOption(options, key, values, changed)
}

func renameRegistrationPolicyOption(options *map[string]Option, oldName, newName string, changed *[]groupRenameOption) error {
	key := RegistrationGroupPolicyOptionKey
	raw, exists := decodeOption(options, key)
	if !exists {
		return nil
	}
	var policy RegistrationGroupPolicy
	if err := common.UnmarshalJsonStr(raw, &policy); err != nil {
		return fmt.Errorf("invalid option %s", key)
	}
	if policy.DefaultGroup == oldName {
		policy.DefaultGroup = newName
	}
	for source, group := range policy.SourceOverrides {
		if group == oldName {
			policy.SourceOverrides[source] = newName
		}
	}
	return setRenamedOption(options, key, policy, changed)
}
