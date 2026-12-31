package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/middleware"
	"github.com/songquanpeng/one-api/model"
)

func GetVirtualModels(c *gin.Context) {
	config := model.GetVirtualModels()
	var channels []struct {
		ID     int    `json:"id"`
		Name   string `json:"name"`
		Models string `json:"models"`
		Status int    `json:"status"`
	}
	if err := model.DB.Model(&model.Channel{}).Select("id", "name", "models", "status").Order("id desc").Find(&channels).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "unable to load virtual models"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": gin.H{
		"routes":   config.Routes,
		"channels": channels,
		"version":  config.Version,
		"runtime":  model.VirtualRuntimeSnapshot(config.Routes),
	}})
}

func SaveVirtualModels(c *gin.Context) {
	rawMatch := c.GetHeader("If-Match")
	if len(rawMatch) < 3 || rawMatch[0] != '"' || rawMatch[len(rawMatch)-1] != '"' {
		c.JSON(http.StatusPreconditionRequired, gin.H{"success": false, "message": "If-Match is required"})
		return
	}
	expectedVersion := rawMatch[1 : len(rawMatch)-1]
	if strings.Contains(expectedVersion, `"`) {
		c.JSON(http.StatusPreconditionRequired, gin.H{"success": false, "message": "If-Match is invalid"})
		return
	}
	var request struct {
		Routes []model.VirtualModelRoute `json:"routes"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.Routes == nil || decoder.Decode(new(any)) != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid virtual model request"})
		return
	}
	if scope := middleware.AgentScope(c); scope == "write" {
		current := model.GetVirtualModels()
		if expectedVersion != current.Version {
			c.JSON(http.StatusPreconditionFailed, gin.H{"success": false, "message": "virtual model configuration changed; reload and retry"})
			return
		}
		names := make(map[string]struct{}, len(request.Routes))
		for _, route := range request.Routes {
			names[strings.TrimSpace(route.Name)] = struct{}{}
		}
		if len(request.Routes) == 0 && len(current.Routes) > 0 {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "dangerous agent scope required to clear virtual models"})
			return
		}
		for _, route := range current.Routes {
			if _, retained := names[route.Name]; !retained {
				c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "dangerous agent scope required to delete virtual models"})
				return
			}
		}
	}
	version, err := model.SaveVirtualModels(model.VirtualModelsConfig{Routes: request.Routes}, expectedVersion)
	if err != nil {
		if err == model.ErrVirtualModelsConflict {
			c.JSON(http.StatusPreconditionFailed, gin.H{"success": false, "message": "virtual model configuration changed; reload and retry"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid virtual model configuration"})
		return
	}
	c.Header("ETag", `"`+version+`"`)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": gin.H{"version": version}})
}
