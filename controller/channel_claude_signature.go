package controller

import (
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/claudesignature"
	"github.com/gin-gonic/gin"
)

// ChannelClaudeSignatureCapture reads or updates the dedicated capture config.
func ChannelClaudeSignatureCapture(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid channel id"})
		return
	}
	if c.Request.Method == http.MethodPut {
		var config model.ClaudeSignatureCapture
		if err := c.ShouldBindJSON(&config); err != nil || config.BindingID <= 0 || config.Version <= 0 || config.CheckV2Freshness && !config.Recording {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid signature capture configuration"})
			return
		}
		if config.Recording && !claudesignature.Available() {
			c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": "signature reporter is not configured"})
			return
		}
		if err := model.UpdateClaudeSignatureCapture(c.Request.Context(), id, config); err != nil {
			common.ApiError(c, err)
			return
		}
		if common.MemoryCacheEnabled {
			model.InitChannelCache()
		}
	}
	channel, err := model.GetChannelById(id, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, channel.ClaudeSignatureCapture)
}
