package model

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	groupAccessBackupOptionKey = "GroupAccessMigrationBackup"
)

var (
	groupAccessWriteMutex     = sync.Mutex{}
	ErrGroupAccessNotMigrated = errors.New("group access migration has not been activated")
	ErrGroupAccessConflict    = errors.New("group access settings changed; reload before saving")
)

type GroupAccessUpdate struct {
	Descriptions         map[string]string `json:"descriptions"`
	Public               map[string]bool   `json:"public"`
	ExpectedDescriptions map[string]string `json:"expected_descriptions"`
	ExpectedPublic       map[string]bool   `json:"expected_public"`
}

type GroupAccessPatch struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Public      *bool   `json:"public"`
	Delete      bool    `json:"delete"`
}

func groupAccessValues(tx *gorm.DB) (map[string]string, error) {
	if _, err := lockGroupReferences(tx); err != nil {
		return nil, err
	}
	// The backup row is a durable per-installation mutex, including when the
	// two configuration rows do not yet exist. Database locks serialize
	// administrators across blue/green instances as well as inside a process.
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&Option{Key: groupAccessBackupOptionKey, Value: ""}).Error; err != nil {
		return nil, err
	}
	var options []Option
	if err := lockForUpdate(tx).Where(clause.IN{Column: clause.Column{Name: "key"}, Values: []any{"UserUsableGroups", GroupPublicOptionKey, "GroupRatio", groupAccessBackupOptionKey}}).Order(clause.OrderByColumn{Column: clause.Column{Name: "key"}}).Find(&options).Error; err != nil {
		return nil, err
	}
	values := make(map[string]string, len(options))
	for _, option := range options {
		values[option.Key] = option.Value
	}
	if _, ok := values["UserUsableGroups"]; !ok {
		values["UserUsableGroups"] = setting.UserUsableGroups2JSONString()
	}
	return values, nil
}

func decodeGroupAccess(values map[string]string) (map[string]string, map[string]bool, error) {
	var descriptions map[string]string
	if err := common.UnmarshalJsonStr(values["UserUsableGroups"], &descriptions); err != nil || descriptions == nil {
		return nil, nil, errors.New("invalid group descriptions")
	}
	raw, ok := values[GroupPublicOptionKey]
	if !ok {
		return nil, nil, ErrGroupAccessNotMigrated
	}
	var public map[string]bool
	if err := common.UnmarshalJsonStr(raw, &public); err != nil || public == nil {
		return nil, nil, errors.New("invalid group public visibility")
	}
	return descriptions, public, nil
}

func saveGroupAccess(tx *gorm.DB, descriptions map[string]string, public map[string]bool) (string, string, error) {
	descJSON, err := common.Marshal(descriptions)
	if err != nil {
		return "", "", err
	}
	publicJSON, err := common.Marshal(public)
	if err != nil {
		return "", "", err
	}
	for _, option := range []Option{{Key: "UserUsableGroups", Value: string(descJSON)}, {Key: GroupPublicOptionKey, Value: string(publicJSON)}} {
		if err := tx.Save(&option).Error; err != nil {
			return "", "", err
		}
	}
	return string(descJSON), string(publicJSON), nil
}

// MigrateGroupAccess preserves the legacy public set without copying legacy
// custom descriptions. Call only after old New API and Tools writers stop.
func MigrateGroupAccess() error {
	groupAccessWriteMutex.Lock()
	defer groupAccessWriteMutex.Unlock()
	var descriptionsJSON, publicJSON string
	err := DB.Transaction(func(tx *gorm.DB) error {
		values, err := groupAccessValues(tx)
		if err != nil {
			return err
		}
		if _, exists := values[GroupPublicOptionKey]; exists {
			if _, _, err := decodeGroupAccess(values); err != nil {
				return err
			}
			descriptionsJSON, publicJSON = values["UserUsableGroups"], values[GroupPublicOptionKey]
			return nil
		}
		var descriptions map[string]string
		if err := common.UnmarshalJsonStr(values["UserUsableGroups"], &descriptions); err != nil || descriptions == nil {
			return errors.New("invalid legacy UserUsableGroups")
		}
		public := make(map[string]bool, len(descriptions))
		for name := range descriptions {
			public[name] = true
		}
		var ratios map[string]float64
		if raw := values["GroupRatio"]; raw != "" {
			if err := common.UnmarshalJsonStr(raw, &ratios); err != nil || ratios == nil {
				return errors.New("invalid GroupRatio")
			}
			for name := range ratios {
				if _, exists := public[name]; !exists {
					public[name] = false
				}
			}
		}
		// Keep only the legacy public snapshot for rollback verification.
		backup, err := common.Marshal(map[string]string{"UserUsableGroups": values["UserUsableGroups"]})
		if err != nil {
			return err
		}
		if values[groupAccessBackupOptionKey] == "" {
			if err := tx.Save(&Option{Key: groupAccessBackupOptionKey, Value: string(backup)}).Error; err != nil {
				return err
			}
		}
		encodedPublic, err := common.Marshal(public)
		if err != nil {
			return err
		}
		publicJSON = string(encodedPublic)
		descriptionsJSON = values["UserUsableGroups"]
		return tx.Save(&Option{Key: GroupPublicOptionKey, Value: publicJSON}).Error
	})
	if err != nil {
		return err
	}
	if descriptionsJSON != "" {
		if err := publishGroupAccess(descriptionsJSON, publicJSON); err != nil {
			return err
		}
	}
	return nil
}

// RollbackGroupAccess restores the pre-migration public membership so an old
// binary can safely run again. Old readers cannot understand GroupPublic and
// would otherwise treat every stored private description as a public group.
func RollbackGroupAccess() error {
	groupAccessWriteMutex.Lock()
	defer groupAccessWriteMutex.Unlock()
	var descriptionsJSON string
	err := DB.Transaction(func(tx *gorm.DB) error {
		values, err := groupAccessValues(tx)
		if err != nil {
			return err
		}
		if _, _, err := decodeGroupAccess(values); err != nil {
			return err
		}
		backupRaw := values[groupAccessBackupOptionKey]
		if backupRaw == "" {
			return errors.New("group access migration backup is empty")
		}
		var backup map[string]string
		if err := common.UnmarshalJsonStr(backupRaw, &backup); err != nil {
			return errors.New("invalid group access migration backup")
		}
		descriptionsJSON = backup["UserUsableGroups"]
		if descriptionsJSON == "" {
			return errors.New("group access migration backup is incomplete")
		}
		if err := tx.Save(&Option{Key: "UserUsableGroups", Value: descriptionsJSON}).Error; err != nil {
			return err
		}
		return tx.Delete(&Option{Key: GroupPublicOptionKey}).Error
	})
	if err != nil {
		return err
	}
	if err := setting.UpdateGroupAccessSnapshot(descriptionsJSON, nil); err != nil {
		return err
	}
	if err := updateOptionMapBatch([]optionMapEntry{{key: "UserUsableGroups", value: descriptionsJSON}}); err != nil {
		return err
	}
	common.OptionMapRWMutex.Lock()
	delete(common.OptionMap, GroupPublicOptionKey)
	common.OptionMapRWMutex.Unlock()
	BumpSyncTopic(SyncTopicOptions)
	return nil
}

func publishGroupAccess(descriptionsJSON, publicJSON string) error {
	BumpSyncTopic(SyncTopicOptions)
	return updateOptionMapBatch([]optionMapEntry{{key: "UserUsableGroups", value: descriptionsJSON}, {key: GroupPublicOptionKey, value: publicJSON}})
}

func UpdateGroupAccess(update GroupAccessUpdate) error {
	if update.Descriptions == nil || update.Public == nil || update.ExpectedDescriptions == nil || update.ExpectedPublic == nil {
		return errors.New("group access maps and expected snapshots are required")
	}
	for name := range update.Descriptions {
		if name == "" || strings.TrimSpace(name) != name {
			return errors.New("invalid group name")
		}
	}
	for name := range update.Public {
		if name == "" || strings.TrimSpace(name) != name {
			return errors.New("invalid group name")
		}
	}
	groupAccessWriteMutex.Lock()
	defer groupAccessWriteMutex.Unlock()
	var descJSON, publicJSON string
	err := DB.Transaction(func(tx *gorm.DB) error {
		values, err := groupAccessValues(tx)
		if err != nil {
			return err
		}
		descriptions, public, err := decodeGroupAccess(values)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(descriptions, update.ExpectedDescriptions) || !reflect.DeepEqual(public, update.ExpectedPublic) {
			return ErrGroupAccessConflict
		}
		descJSON, publicJSON, err = saveGroupAccess(tx, update.Descriptions, update.Public)
		return err
	})
	if err != nil {
		return err
	}
	return publishGroupAccess(descJSON, publicJSON)
}

func PatchGroupAccess(patch GroupAccessPatch) error {
	if patch.Name == "" || strings.TrimSpace(patch.Name) != patch.Name || (patch.Description == nil && patch.Public == nil && !patch.Delete) || (patch.Delete && (patch.Description != nil || patch.Public != nil)) {
		return errors.New("invalid group access update")
	}
	groupAccessWriteMutex.Lock()
	defer groupAccessWriteMutex.Unlock()
	var descJSON, publicJSON string
	err := DB.Transaction(func(tx *gorm.DB) error {
		values, err := groupAccessValues(tx)
		if err != nil {
			return err
		}
		descriptions, public, err := decodeGroupAccess(values)
		if err != nil {
			return err
		}
		var ratios map[string]float64
		if err := common.UnmarshalJsonStr(values["GroupRatio"], &ratios); err != nil {
			return fmt.Errorf("invalid GroupRatio: %w", err)
		}
		if _, exists := ratios[patch.Name]; !exists && !patch.Delete {
			return errors.New("group is not configured")
		}
		if patch.Delete {
			delete(descriptions, patch.Name)
			delete(public, patch.Name)
		}
		if patch.Description != nil {
			descriptions[patch.Name] = *patch.Description
		}
		if patch.Public != nil {
			public[patch.Name] = *patch.Public
		}
		descJSON, publicJSON, err = saveGroupAccess(tx, descriptions, public)
		return err
	})
	if err != nil {
		return err
	}
	return publishGroupAccess(descJSON, publicJSON)
}
