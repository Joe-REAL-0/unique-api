package controller

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/common/helper"
	"github.com/songquanpeng/one-api/internal/channelapi"
	"github.com/songquanpeng/one-api/middleware"
	"github.com/songquanpeng/one-api/model"
	"gorm.io/gorm"
)

func channelError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"success": false, "message": message})
}

func channelDBError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		channelError(c, http.StatusNotFound, "channel not found")
	case errors.Is(err, model.ErrChannelNotDisabled):
		channelError(c, http.StatusForbidden, "editing a live channel requires dangerous scope and confirmation")
	default:
		channelError(c, http.StatusInternalServerError, "channel operation failed")
	}
}

func agentChannel(ch *model.Channel) channelapi.View {
	return channelapi.View{
		ID: ch.Id, Name: ch.Name, Status: ch.Status, Type: ch.Type,
		Group: ch.Group, Models: ch.Models, ModelMapping: ch.ModelMapping,
		Priority: ch.Priority, Weight: ch.Weight, UsedQuota: ch.UsedQuota,
		Balance: ch.Balance, BalanceUpdatedTime: ch.BalanceUpdatedTime,
		CreatedTime: ch.CreatedTime, ResponseTime: ch.ResponseTime, TestTime: ch.TestTime,
	}
}

func sendChannels(c *gin.Context, channels []*model.Channel, err error) {
	if err != nil {
		channelDBError(c, err)
		return
	}
	var data any = channels
	if middleware.AgentScope(c) != "" {
		views := make([]channelapi.View, len(channels))
		for i, ch := range channels {
			views[i] = agentChannel(ch)
		}
		data = views
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": data})
}

func GetAllChannels(c *gin.Context) {
	p, _ := strconv.Atoi(c.Query("p"))
	if p < 0 {
		p = 0
	}
	channels, err := model.GetAllChannels(p*config.ItemsPerPage, config.ItemsPerPage, "limited")
	sendChannels(c, channels, err)
}

func SearchChannels(c *gin.Context) {
	channels, err := model.SearchChannels(c.Query("keyword"))
	sendChannels(c, channels, err)
}

func lookupChannel(c *gin.Context, credentials bool) *model.Channel {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		channelError(c, http.StatusBadRequest, "invalid channel ID")
		return nil
	}
	ch, err := model.GetChannelById(id, credentials)
	if err != nil {
		channelDBError(c, err)
		return nil
	}
	return ch
}

func GetChannel(c *gin.Context) {
	ch := lookupChannel(c, false)
	if ch == nil {
		return
	}
	var data any = ch
	if middleware.AgentScope(c) != "" {
		data = agentChannel(ch)
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": data})
}

// Keep the browser's batch and provider-specific fields separate from the
// narrower agent API. In particular, never let an agent redirect a stored key
// or provider credential by changing a destination, type or config.
func bindChannel(c *gin.Context, create bool) *model.Channel {
	scope := middleware.AgentScope(c)
	if scope == "" {
		var ch model.Channel
		if c.ShouldBindJSON(&ch) != nil || (!create && ch.Id <= 0) {
			channelError(c, http.StatusBadRequest, "invalid channel")
			return nil
		}
		return &ch
	}
	var input channelapi.Write
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20))
	if d.Decode(&input) != nil || d.Decode(new(any)) != io.EOF {
		channelError(c, http.StatusBadRequest, "invalid channel fields")
		return nil
	}
	if create && input.Status == 0 {
		input.Status = channelapi.Disabled
	}
	if scope != "dangerous" && (scope != "write" || (!create && input.Status != 0)) {
		channelError(c, http.StatusForbidden, "insufficient channel permissions")
		return nil
	}
	if err := input.Validate(create); err != nil {
		channelError(c, http.StatusBadRequest, err.Error())
		return nil
	}
	return &model.Channel{
		Id: input.ID, Name: input.Name, Type: input.Type, Status: input.Status,
		BaseURL: input.BaseURL, Key: input.Key, Group: input.Group, Models: input.Models,
		ModelMapping: input.ModelMapping, Priority: input.Priority, Weight: input.Weight,
	}
}

func AddChannel(c *gin.Context) {
	channel := bindChannel(c, true)
	if channel == nil {
		return
	}
	channel.CreatedTime = helper.GetTimestamp()
	keys := strings.Split(channel.Key, "\n")
	channels := make([]model.Channel, 0, len(keys))
	for _, key := range keys {
		if key == "" {
			continue
		}
		localChannel := *channel
		localChannel.Key = key
		channels = append(channels, localChannel)
	}
	if len(channels) == 0 {
		channelError(c, http.StatusBadRequest, "missing channel key")
		return
	}
	if err := model.BatchInsertChannels(channels); err != nil {
		channelDBError(c, err)
		return
	}
	if config.MemoryCacheEnabled && channels[0].Status == model.ChannelStatusEnabled {
		model.InitChannelCache()
	}
	ids := make([]int, len(channels))
	for i := range channels {
		ids[i] = channels[i].Id
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": gin.H{"id": ids[0], "ids": ids}})
}

func DeleteChannel(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		channelError(c, http.StatusBadRequest, "invalid channel ID")
		return
	}
	channel := model.Channel{Id: id}
	if err := channel.Delete(); err != nil {
		channelDBError(c, err)
		return
	}
	if config.MemoryCacheEnabled {
		model.InitChannelCache()
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": ""})
}

func DeleteDisabledChannel(c *gin.Context) {
	rows, err := model.DeleteDisabledChannel()
	if err != nil {
		channelDBError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": rows})
}

func UpdateChannel(c *gin.Context) {
	channel := bindChannel(c, false)
	if channel == nil {
		return
	}
	disabledOnly := middleware.AgentScope(c) == "write" || c.GetHeader("X-UAPI-Disabled-Only") == "true"
	if err := channel.UpdateWithGuard(disabledOnly); err != nil {
		channelDBError(c, err)
		return
	}
	if config.MemoryCacheEnabled && !disabledOnly {
		model.InitChannelCache()
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": agentChannel(channel)})
}
