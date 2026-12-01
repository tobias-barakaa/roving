package ai

import (
	"errors"
	"net/http"
	"strings"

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

	}
}

type saveProviderRequest struct {
	APIKey string `json:"apiKey" binding:"required"`
}

type savePreferenceRequest struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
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

func (h *Handler) writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})

	case errors.Is(err, ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid AI request"})

	case errors.Is(err, ErrInvalidEncryptionKey):
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "AI encryption is not configured",
		})

	default:
		// Never log request bodies, provider keys, or decrypted credentials.
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "something went wrong",
		})
	}
}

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
