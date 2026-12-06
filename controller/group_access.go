package controller

import (
	"errors"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

func groupAccessError(c *gin.Context, err error) {
	if errors.Is(err, model.ErrGroupAccessConflict) || errors.Is(err, model.ErrGroupAccessNotMigrated) {
		common.ApiErrorStatus(c, http.StatusConflict, err)
		return
	}
	common.ApiError(c, err)
}

// MigrateGroupAccess is invoked only after all old readers have stopped.
func MigrateGroupAccess(c *gin.Context) {
	var input struct {
		LegacyReadersStopped bool `json:"legacy_readers_stopped"`
	}
	if err := common.DecodeJson(c.Request.Body, &input); err != nil || !input.LegacyReadersStopped {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	if err := model.MigrateGroupAccess(); err != nil {
		groupAccessError(c, err)
		return
	}
	recordManageAudit(c, "group_access.migrate", nil)
	common.ApiSuccess(c, nil)
}

func RollbackGroupAccess(c *gin.Context) {
	var input struct {
		LegacyReadersStopped bool `json:"legacy_readers_stopped"`
	}
	if err := common.DecodeJson(c.Request.Body, &input); err != nil || !input.LegacyReadersStopped {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	if err := model.RollbackGroupAccess(); err != nil {
		groupAccessError(c, err)
		return
	}
	recordManageAudit(c, "group_access.rollback", nil)
	common.ApiSuccess(c, nil)
}

func UpdateGroupAccess(c *gin.Context) {
	var input model.GroupAccessUpdate
	if err := common.DecodeJson(c.Request.Body, &input); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	if err := model.UpdateGroupAccess(input); err != nil {
		groupAccessError(c, err)
		return
	}
	recordManageAudit(c, "group_access.update", nil)
	common.ApiSuccess(c, nil)
}

func PatchGroupAccess(c *gin.Context) {
	var input model.GroupAccessPatch
	if err := common.DecodeJson(c.Request.Body, &input); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	if err := model.PatchGroupAccess(input); err != nil {
		groupAccessError(c, err)
		return
	}
	recordManageAudit(c, "group_access.patch", map[string]any{"group": input.Name})
	common.ApiSuccess(c, nil)
}

func RenameGroup(c *gin.Context) {
	var input model.GroupRenameRequest
	if err := common.DecodeJson(c.Request.Body, &input); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	input.ActorID = c.GetInt("id")
	if err := model.RenameGroup(input); err != nil {
		if errors.Is(err, model.ErrGroupRenameExists) || errors.Is(err, model.ErrGroupRenameInvalid) {
			common.ApiErrorStatus(c, http.StatusConflict, err)
			return
		}
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "group.rename", map[string]any{
		"old_name": input.OldName,
		"new_name": input.NewName,
	})
	common.ApiSuccess(c, nil)
}
