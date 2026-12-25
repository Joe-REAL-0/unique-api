package controller

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common/ctxkey"
	"github.com/songquanpeng/one-api/common/logger"
	"github.com/songquanpeng/one-api/middleware"
	"github.com/songquanpeng/one-api/model"
	"github.com/songquanpeng/one-api/monitor"
	"github.com/songquanpeng/one-api/relay/channeltype"
	relaymodel "github.com/songquanpeng/one-api/relay/model"
	"github.com/songquanpeng/one-api/relay/relaymode"
)

const virtualRouteProbeConcurrency = 8

func virtualCandidateChannel(candidate model.VirtualModelCandidate) (*model.Channel, string) {
	channel, err := candidate.Channel()
	if err != nil || channel.Status != model.ChannelStatusEnabled || channel.Type <= channeltype.Unknown || channel.Type >= channeltype.Dummy {
		return nil, ""
	}
	actual := candidate.Model
	if mapped := channel.GetModelMapping()[actual]; mapped != "" {
		actual = mapped
	}
	return channel, actual
}

func checkVirtualCandidates(ctx context.Context, candidates []model.VirtualModelCandidate) []bool {
	available := make([]bool, len(candidates))
	sem := make(chan struct{}, virtualRouteProbeConcurrency)
	var wg sync.WaitGroup
probeLoop:
	for i, candidate := range candidates {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			break probeLoop
		}
		wg.Add(1)
		go func(i int, candidate model.VirtualModelCandidate) {
			defer wg.Done()
			defer func() { <-sem }()
			channel, actual := virtualCandidateChannel(candidate)
			if channel != nil {
				available[i] = probeVirtualModel(ctx, channel, actual) == nil
			}
		}(i, candidate)
	}
	wg.Wait()
	return available
}

func relayVirtualModel(c *gin.Context, route *model.VirtualModelRoute) {
	ctx := c.Request.Context()
	mode := relaymode.GetByPath(c.Request.URL.Path)
	try := func(candidate model.VirtualModelCandidate) (bool, bool) {
		channel, actual := virtualCandidateChannel(candidate)
		if channel == nil {
			return false, false
		}
		middleware.SetupContextForSelectedChannel(c, channel, route.Name)
		c.Set(ctxkey.ModelMapping, map[string]string{route.Name: actual})
		bizErr := relayVirtualAttempt(c, mode)
		if ctx.Err() != nil {
			return false, true
		}
		if bizErr == nil {
			monitor.Emit(channel.Id, true)
			return true, true
		}
		if bizErr.Type == "one_api_error" {
			switch bizErr.Code {
			case "invalid_text_request", "get_user_quota_failed", "insufficient_user_quota", "decrease_user_quota_failed", "pre_consume_token_quota_failed":
				c.JSON(bizErr.StatusCode, gin.H{"error": bizErr.Error})
				return true, true
			}
		}
		logger.Errorf(ctx, "virtual model %s: channel %d model %s failed (status %d)", route.Name, channel.Id, actual, bizErr.StatusCode)
		monitor.Emit(channel.Id, false)
		// Once streaming has started, another answer would corrupt this stream.
		return false, c.Writer.Written()
	}
	if !route.TryCandidates(ctx, checkVirtualCandidates, try) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": relaymodel.Error{
			Message: "虚拟模型所有上游均不可用", Type: "one_api_error", Code: "virtual_model_unavailable",
		}})
	}
}

// Bound time to first output without imposing a total duration on a live stream.
func relayVirtualAttempt(c *gin.Context, mode int) *relaymodel.ErrorWithStatusCode {
	request, writer := c.Request, c.Writer
	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()
	timer := time.AfterFunc(2*time.Minute, cancel)
	defer timer.Stop()
	c.Request = request.WithContext(ctx)
	c.Writer = &virtualWriter{ResponseWriter: writer, timer: timer}
	defer func() { c.Request, c.Writer = request, writer }()
	headers := writer.Header().Clone()
	err := relayHelper(c, mode)
	if err != nil && !writer.Written() {
		// A failed stream may already have staged SSE headers.
		for key := range writer.Header() {
			delete(writer.Header(), key)
		}
		for key, values := range headers {
			writer.Header()[key] = values
		}
	}
	return err
}

type virtualWriter struct {
	gin.ResponseWriter
	timer *time.Timer
}

func (w *virtualWriter) Write(data []byte) (int, error) {
	w.timer.Stop()
	return w.ResponseWriter.Write(data)
}

func (w *virtualWriter) WriteString(data string) (int, error) {
	w.timer.Stop()
	return w.ResponseWriter.WriteString(data)
}
