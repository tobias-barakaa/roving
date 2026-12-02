package ai

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"roving/backend/internal/auth"
)

type Handler struct {
	svc         *Service
	requireAuth gin.HandlerFunc
}

func NewHandler(svc *Service, requireAuth gin.HandlerFunc) *Handler {
	return &Handler{
		svc:         svc,
		requireAuth: requireAuth,
	}
}

func (h *Handler) Routes(rg *gin.RouterGroup) {
	ai := rg.Group("/ai", h.requireAuth)
	{
		ai.GET("/providers", h.listProviders)
		ai.PUT("/providers/:provider", h.saveProvider)
		ai.DELETE("/providers/:provider", h.deleteProvider)

		ai.GET("/preferences", h.getPreferences)
		ai.PUT("/preferences", h.savePreferences)
		ai.GET("/providers/:provider/models", h.listModels)
		ai.POST("/providers/:provider/verify", h.verifyProvider)
		ai.POST("/chat", h.chat)

	}
}

type saveProviderRequest struct {
	APIKey string `json:"apiKey" binding:"required"`
}

type savePreferenceRequest struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type chatRequest struct {
	Message string `json:"message" binding:"required"`
}

func (h *Handler) listProviders(c *gin.Context) {
	providers, err := h.svc.ListCredentials(
		c.Request.Context(),
		auth.UserID(c),
	)
	if err != nil {
		h.writeErr(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"providers": providers})
}

func (h *Handler) saveProvider(c *gin.Context) {
	var req saveProviderRequest
	if !bindAI(c, &req) {
		return
	}

	provider := strings.TrimSpace(c.Param("provider"))

	err := h.svc.SaveCredential(
		c.Request.Context(),
		auth.UserID(c),
		provider,
		req.APIKey,
	)
	if err != nil {
		h.writeErr(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *Handler) deleteProvider(c *gin.Context) {
	provider := strings.TrimSpace(c.Param("provider"))

	if err := h.svc.DeleteCredential(
		c.Request.Context(),
		auth.UserID(c),
		provider,
	); err != nil {
		h.writeErr(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *Handler) getPreferences(c *gin.Context) {
	preference, err := h.svc.GetPreference(
		c.Request.Context(),
		auth.UserID(c),
	)
	if err != nil {
		h.writeErr(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"provider":  preference.DefaultProvider,
		"model":     preference.DefaultModel,
		"updatedAt": preference.UpdatedAt,
	})
}

func (h *Handler) savePreferences(c *gin.Context) {
	var req savePreferenceRequest
	if !bindAI(c, &req) {
		return
	}

	err := h.svc.SavePreference(
		c.Request.Context(),
		auth.UserID(c),
		req.Provider,
		req.Model,
	)
	if err != nil {
		h.writeErr(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func bindAI(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)

	if err := c.ShouldBindJSON(dst); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid request body",
		})
		return false
	}

	return true
}

// func (h *Handler) writeErr(c *gin.Context, err error) {
// 	switch {
// 	case errors.Is(err, ErrNotFound):
// 		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})

// 	case errors.Is(err, ErrInvalid):
// 		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid AI request"})

// 	case errors.Is(err, ErrInvalidEncryptionKey):
// 		c.JSON(http.StatusServiceUnavailable, gin.H{
// 			"error": "AI encryption is not configured",
// 		})

// 		switch {
// 		case errors.Is(err, ErrNotFound):
// 			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})

// 		case errors.Is(err, ErrInvalid):
// 			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid AI request"})

// 		case errors.Is(err, ErrPreferenceNotConfigured):
// 			c.JSON(http.StatusConflict, gin.H{
// 				"error": "configure an AI provider and default model first",
// 			})

// 		case errors.Is(err, ErrProviderUnauthorized):
// 			c.JSON(http.StatusBadGateway, gin.H{
// 				"error": "the AI provider rejected your saved API key",
// 			})

// 		case errors.Is(err, ErrModelUnavailable):
// 			c.JSON(http.StatusUnprocessableEntity, gin.H{
// 				"error": "the selected AI model is unavailable",
// 			})

// 		case errors.Is(err, ErrProviderUnavailable):
// 			c.JSON(http.StatusServiceUnavailable, gin.H{
// 				"error": "the AI provider is temporarily unavailable",
// 			})

// 		case errors.Is(err, ErrProviderResponse):
// 			c.JSON(http.StatusBadGateway, gin.H{
// 				"error": "the AI provider returned an invalid response",
// 			})

// 		case errors.Is(err, ErrProviderNotConfigured),
// 			errors.Is(err, ErrInvalidEncryptionKey):
// 			c.JSON(http.StatusServiceUnavailable, gin.H{
// 				"error": "AI service is not configured",
// 			})

// 		default:
// 			c.JSON(http.StatusInternalServerError, gin.H{
// 				"error": "something went wrong",
// 			})
// 		}

// 	default:
// 		// Never log request bodies, provider keys, or decrypted credentials.
// 		c.JSON(http.StatusInternalServerError, gin.H{
// 			"error": "something went wrong",
// 		})
// 	}
// }

func (h *Handler) listModels(c *gin.Context) {
	userID := auth.UserID(c)
	provider := c.Param("provider")

	models, err := h.svc.ListModels(
		c.Request.Context(),
		userID,
		provider,
	)
	if err != nil {
		h.writeErr(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"models": models,
	})
}

func (h *Handler) verifyProvider(c *gin.Context) {
	userID := auth.UserID(c)
	provider := c.Param("provider")

	if err := h.svc.VerifyProvider(
		c.Request.Context(),
		userID,
		provider,
	); err != nil {
		h.writeErr(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *Handler) chat(c *gin.Context) {
	var req chatRequest
	if !bindAI(c, &req) {
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 90*time.Second)
	defer cancel()

	result, err := h.svc.Chat(
		ctx,
		auth.UserID(c),
		req.Message,
	)
	if err != nil {
		h.writeErr(c, err)
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *Handler) writeErr(c *gin.Context, err error) {
	// Server-side log so the real cause is visible (never logs keys or bodies we send).
	if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrInvalid) {
		log.Printf("ai: %s %s: %v", c.Request.Method, c.FullPath(), err)
	}
	switch {
	case errors.Is(err, ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"error": "not found",
		})

	case errors.Is(err, ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid AI request",
		})

	case errors.Is(err, ErrPreferenceNotConfigured):
		c.JSON(http.StatusConflict, gin.H{
			"error": "configure an AI provider and default model first",
		})

	case errors.Is(err, ErrProviderUnauthorized):
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "the AI provider rejected your saved API key",
		})

	case errors.Is(err, ErrModelUnavailable):
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error": "the selected AI model is unavailable",
		})

	case errors.Is(err, context.DeadlineExceeded):
		c.JSON(http.StatusGatewayTimeout, gin.H{
			"error": "the AI provider took too long to answer",
		})

	case errors.Is(err, ErrProviderUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "the AI provider is temporarily unavailable",
		})

	case errors.Is(err, ErrProviderResponse):
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "the AI provider returned an invalid response",
		})

	case errors.Is(err, ErrProviderNotConfigured),
		errors.Is(err, ErrInvalidEncryptionKey):
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "AI service is not configured",
		})

	case errors.Is(err, ErrProviderPaymentRequired):
		c.JSON(http.StatusPaymentRequired, gin.H{
			"error": "your AI provider requires payment or available inference credits",
		})

	default:
		// Do not log request bodies, API keys, or decrypted credentials.
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "something went wrong",
		})
	}
}
