package controller

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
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
	err := model.DB.Model(&model.Channel{}).Select("id", "name", "models", "status").Order("id desc").Find(&channels).Error
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": gin.H{"routes": config.Routes, "channels": channels}})
}

func SaveVirtualModels(c *gin.Context) {
	var request model.VirtualModelsConfig
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || request.Routes == nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "invalid virtual model request"})
		return
	}
	if err := model.SaveVirtualModels(request); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}
