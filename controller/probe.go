package controller

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/model"
	"gorm.io/gorm"
)

func probeError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"success": false, "message": message})
}

func decodeProbeRequest(c *gin.Context, dst any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		probeError(c, http.StatusBadRequest, "invalid probe request")
		return false
	}
	return true
}

func probeChannelByID(c *gin.Context) *model.Channel {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		probeError(c, http.StatusBadRequest, "invalid channel id")
		return nil
	}
	ch, err := model.GetChannelById(id, true)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			probeError(c, http.StatusNotFound, "channel not found")
		} else {
			probeError(c, http.StatusInternalServerError, "cannot load channel")
		}
		return nil
	}
	return ch
}

// DiscoverChannelModels never issues a generation request or changes registration.
func DiscoverChannelModels(c *gin.Context) {
	ch := probeChannelByID(c)
	if ch == nil {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), virtualProbeTimeout)
	defer cancel()
	first, _, _ := strings.Cut(ch.Models, ",")
	p, reason := newProviderProbe(ctx, ch, mappedChannelModel(ch, strings.TrimSpace(first)))
	if reason != "" {
		probeError(c, http.StatusBadGateway, reason)
		return
	}
	ids, reason := p.list("")
	if reason != "" {
		probeError(c, http.StatusBadGateway, reason)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": gin.H{"models": ids}})
}

// ProbeChannel accepts a disabled channel for preflight checks. It does not
// report to the health monitor, update channel status or touch virtual pools.
func ProbeChannel(c *gin.Context) {
	var request struct {
		Model string `json:"model"`
	}
	if c.Request.ContentLength != 0 && !decodeProbeRequest(c, &request) {
		return
	}
	ch := probeChannelByID(c)
	if ch == nil {
		return
	}
	var selected string
	for _, name := range strings.Split(ch.Models, ",") {
		name = strings.TrimSpace(name)
		if name != "" && (request.Model == "" || name == request.Model) {
			selected = name
			break
		}
	}
	if selected == "" {
		probeError(c, http.StatusBadRequest, "model not registered on channel")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), virtualProbeTimeout)
	defer cancel()
	p, reason := newProviderProbe(ctx, ch, mappedChannelModel(ch, selected))
	if reason == "" {
		reason = p.ping()
	}
	data := struct {
		ChannelID int    `json:"channel_id"`
		Model     string `json:"model"`
		model.ProbeResult
	}{ch.Id, selected, model.NewProbeResult(reason)}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": data})
}

func ProbeVirtualModel(c *gin.Context) {
	var request struct {
		Name      string          `json:"name"`
		ChannelID json.RawMessage `json:"channel_id"`
		Model     json.RawMessage `json:"model"`
	}
	if !decodeProbeRequest(c, &request) {
		return
	}
	// Explicit null, zero, or partial selectors must never expand a request
	// for one candidate into a potentially billable probe of the entire route.
	var target model.VirtualModelCandidate
	single := request.ChannelID != nil || request.Model != nil
	if strings.TrimSpace(request.Name) == "" || (single &&
		(json.Unmarshal(request.ChannelID, &target.ChannelID) != nil || target.ChannelID <= 0 ||
			json.Unmarshal(request.Model, &target.Model) != nil || strings.TrimSpace(target.Model) == "")) {
		probeError(c, http.StatusBadRequest, "specify a route name and optionally both channel_id and model")
		return
	}
	route := model.GetVirtualModelRoute(request.Name)
	if route == nil {
		probeError(c, http.StatusNotFound, "virtual model not found")
		return
	}
	start, candidates := 0, route.Candidates
	if single {
		for start < len(candidates) && candidates[start] != target {
			start++
		}
		if start == len(candidates) {
			probeError(c, http.StatusNotFound, "virtual candidate not found")
			return
		}
		candidates = candidates[start : start+1]
	}
	ctx := c.Request.Context()
	results := checkVirtualCandidates(ctx, candidates)
	if ctx.Err() != nil {
		return
	}
	data := gin.H{"name": route.Name, "candidates": route.RecordManualProbes(start, results)}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": data})
}
