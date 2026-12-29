package model

import (
	"context"
	"errors"

	"github.com/QuantumNous/new-api/constant"
	"gorm.io/gorm"
)

// ClaudeSignatureCapture is written only by the capture configuration API.
// Channel forms rebuild their settings and must not overwrite this state.
type ClaudeSignatureCapture struct {
	Recording        bool  `json:"recording"`
	CheckV2Freshness bool  `json:"check_v2_freshness"`
	BindingID        int64 `json:"binding_id"`
	Version          int64 `json:"version"`
}

func UpdateClaudeSignatureCapture(ctx context.Context, channelID int, next ClaudeSignatureCapture) error {
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var channel Channel
		if err := lockForUpdate(tx).Select("id", "type", "claude_signature_recording", "claude_signature_check_v2_freshness", "claude_signature_binding_id", "claude_signature_version").First(&channel, channelID).Error; err != nil {
			return err
		}
		if next.Recording && channel.Type != constant.ChannelTypeSub2API {
			return errors.New("signature monitoring requires a Sub2API channel")
		}
		previous := channel.ClaudeSignatureCapture
		if previous == next {
			return nil
		}
		if next.Version <= previous.Version {
			return errors.New("signature capture version is stale")
		}
		return tx.Model(&Channel{}).Where("id = ?", channelID).Updates(map[string]any{
			"claude_signature_recording":          next.Recording,
			"claude_signature_check_v2_freshness": next.CheckV2Freshness,
			"claude_signature_binding_id":         next.BindingID,
			"claude_signature_version":            next.Version,
		}).Error
	})
}
