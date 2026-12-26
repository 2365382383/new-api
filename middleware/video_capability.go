package middleware

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// ValidateModelVideoRequest runs on the effective body of each task attempt
// after request processing and before the adapter builds an upstream request.
func ValidateModelVideoRequest(c *gin.Context, name string) (int, error) {
	if c.Request.Method != http.MethodPost || common.NormalizeRelayPath(c.Request.URL.Path) != "/v1/videos" || name == "" {
		return 0, nil
	}
	metadata, err := service.ResolveCapabilityMetadata(name)
	if err != nil {
		return http.StatusServiceUnavailable, err
	}
	video, err := metadata.ConfiguredVideoCapability()
	if err != nil {
		return http.StatusServiceUnavailable, err
	}
	if video == nil {
		return 0, nil
	}
	request, err := buildTaskPluginRouteRequest(c)
	if err != nil {
		return http.StatusBadRequest, err
	}
	body, _ := request.Body.(map[string]any)
	if err := video.ValidateRequest(body); err != nil {
		return http.StatusBadRequest, err
	}
	return 0, nil
}
