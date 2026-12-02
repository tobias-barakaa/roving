// internal/library/handler.go
package library

import (
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"roving/backend/internal/auth"
)

type Handler struct {
	svc         *Service
	requireAuth gin.HandlerFunc
}

func NewHandler(svc *Service, requireAuth gin.HandlerFunc) *Handler {
	return &Handler{svc: svc, requireAuth: requireAuth}
}

// Routes mounts /groups/:id/library (":id" is the group, like every other group module).
func (h *Handler) Routes(rg *gin.RouterGroup) {
	g := rg.Group("/groups/:id/library", h.requireAuth)
	{
		g.POST("", h.upload)
		g.GET("", h.list)
		g.GET("/:mid", h.get)
		g.GET("/:mid/download", h.download)
		g.PATCH("/:mid", h.update)
		g.DELETE("/:mid", h.delete)
	}
}

func (h *Handler) upload(c *gin.Context) {
	uid, gid := auth.UserID(c), c.Param("id")
	// Reject outsiders before reading up to 50 MB.
	if err := h.svc.RequireMember(c.Request.Context(), uid, gid); err != nil {
		h.writeErr(c, err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxFileSize+(1<<20))
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			h.writeErr(c, ErrTooLarge)
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "choose a PDF file to upload"})
		}
		return
	}
	f, err := fh.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "could not read the uploaded file"})
		return
	}
	defer f.Close()

	m, err := h.svc.Upload(c.Request.Context(), uid, gid, UploadInput{
		Title: c.PostForm("title"), Description: c.PostForm("description"),
		Author: c.PostForm("author"), Kind: c.PostForm("kind"),
		FileName: fh.Filename, Size: fh.Size, File: f,
	})
	if err != nil {
		h.writeErr(c, err)
		return
	}
	// Re-read so uploadedBy carries the display name.
	if full, _, err := h.svc.Get(c.Request.Context(), uid, gid, m.ID); err == nil {
		m = full
	}
	c.JSON(http.StatusCreated, toResponse(m, uid, true, h.svc.PublicURL(m.FileKey)))
}

type listQuery struct {
	Q      string `form:"q"`
	Kind   string `form:"kind"`
	Sort   string `form:"sort"`
	Limit  int    `form:"limit"`
	Offset int    `form:"offset"`
}

func (h *Handler) list(c *gin.Context) {
	var q listQuery
	_ = c.ShouldBindQuery(&q)
	uid := auth.UserID(c)
	rows, manage, err := h.svc.List(c.Request.Context(), uid, ListFilter{
		GroupID: c.Param("id"), Query: q.Q, Kind: q.Kind, Sort: q.Sort, Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		h.writeErr(c, err)
		return
	}
	out := make([]MaterialResponse, len(rows))
	for i := range rows {
		out[i] = toResponse(&rows[i], uid, manage, h.svc.PublicURL(rows[i].FileKey))
	}
	c.JSON(http.StatusOK, gin.H{"materials": out})
}

func (h *Handler) get(c *gin.Context) {
	uid := auth.UserID(c)
	m, manage, err := h.svc.Get(c.Request.Context(), uid, c.Param("id"), c.Param("mid"))
	if err != nil {
		h.writeErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toResponse(m, uid, manage, h.svc.PublicURL(m.FileKey)))
}

func (h *Handler) download(c *gin.Context) {
	m, rc, err := h.svc.Open(c.Request.Context(), auth.UserID(c), c.Param("id"), c.Param("mid"))
	if err != nil {
		h.writeErr(c, err)
		return
	}
	defer rc.Close()
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Length", strconv.FormatInt(m.FileSize, 10))
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": m.FileName}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	if _, err := io.Copy(c.Writer, rc); err != nil {
		log.Printf("library download: %v", err)
	}
}

func (h *Handler) update(c *gin.Context) {
	var req UpdateRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<16)
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if err := h.svc.Update(c.Request.Context(), auth.UserID(c), c.Param("id"), c.Param("mid"), req); err != nil {
		h.writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) delete(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), auth.UserID(c), c.Param("id"), c.Param("mid")); err != nil {
		h.writeErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) writeErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "only the uploader or a group moderator can do that"})
	case errors.Is(err, ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "that file is larger than 50 MB"})
	case errors.Is(err, ErrStorageNotConfigured):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "file storage is not configured"})
	default:
		log.Printf("library error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "something went wrong"})
	}
}
