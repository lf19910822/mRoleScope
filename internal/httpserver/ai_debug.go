package httpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
	"mrolescope/internal/aitrend"
)

func (r Router) aiTrendDebug(c *gin.Context) {
	if !r.aiDebugConfig.Enabled || r.aiDebug == nil || !isLoopbackOrTrustedSourceRequest(c.Request, r.aiDebugConfig.TrustedSources) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8*1024)
	var request struct {
		Query             string            `json:"query"`
		QueryShapeProfile string            `json:"query_shape_profile,omitempty"`
		SessionID         string            `json:"session_id,omitempty"`
		TraceName         string            `json:"trace_name,omitempty"`
		UserID            string            `json:"user_id,omitempty"`
		Metadata          map[string]string `json:"metadata,omitempty"`
		Tags              []string          `json:"tags,omitempty"`
	}
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || strings.TrimSpace(request.Query) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}

	debugConfig := r.aiDebugConfig
	debugConfig.Langfuse.TraceContext = aitrend.LangfuseTraceContext{
		SessionID: request.SessionID, Name: request.TraceName, UserID: request.UserID,
		Metadata: request.Metadata, Tags: request.Tags,
	}
	if err := aitrend.ValidateLangfuseTraceContext(debugConfig.Langfuse.TraceContext); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_trace_context"})
		return
	}
	if strings.TrimSpace(request.QueryShapeProfile) != "" {
		validator, ok := r.aiDebug.(AITrendDebugProfileValidator)
		if !ok || validator.ValidateDebugQueryShapeProfile(request.QueryShapeProfile) != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
			return
		}
	}
	runContext, err := aitrend.WithQueryShapeProfile(c.Request.Context(), request.QueryShapeProfile)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	writer := bufio.NewWriter(c.Writer)
	recorder, err := aitrend.NewDebugTraceRecorder(func(event aitrend.DebugTraceEvent) error {
		data, marshalErr := json.Marshal(event)
		if marshalErr != nil {
			return marshalErr
		}
		if _, writeErr := writer.Write(append(data, '\n')); writeErr != nil {
			return writeErr
		}
		if flushErr := writer.Flush(); flushErr != nil {
			return flushErr
		}
		if flusher, ok := c.Writer.(http.Flusher); ok {
			flusher.Flush()
		}
		return nil
	}, r.aiDebugConfig.MaxEvents, r.aiDebugConfig.MaxBytes)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "service_unavailable"})
		return
	}
	c.Header("Content-Type", "application/x-ndjson; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	if r.aiDebugConfig.Timeout > 0 {
		var cancel context.CancelFunc
		runContext, cancel = context.WithTimeout(runContext, r.aiDebugConfig.Timeout)
		defer cancel()
	}
	runContext = aitrend.WithLangfuseTraceContext(runContext, debugConfig.Langfuse.TraceContext)
	_ = r.aiDebug.RunDebug(runContext, strings.TrimSpace(request.Query), func(aitrend.StreamEvent) error { return nil }, recorder)
}

func isLoopbackOrTrustedSourceRequest(request *http.Request, trustedSources []netip.Addr) bool {
	if request == nil {
		return false
	}
	addressPort, err := netip.ParseAddrPort(strings.TrimSpace(request.RemoteAddr))
	if err != nil {
		address, parseErr := netip.ParseAddr(strings.TrimSpace(request.RemoteAddr))
		if parseErr != nil {
			return false
		}
		return isLoopbackOrTrustedSource(address.Unmap(), trustedSources)
	}
	return isLoopbackOrTrustedSource(addressPort.Addr().Unmap(), trustedSources)
}

func isLoopbackOrTrustedSource(address netip.Addr, trustedSources []netip.Addr) bool {
	if address.IsLoopback() {
		return true
	}
	for _, trusted := range trustedSources {
		if address == trusted.Unmap() {
			return true
		}
	}
	return false
}
