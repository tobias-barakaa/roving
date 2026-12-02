// internal/library/dto.go
package library

import "time"

type UpdateRequest struct {
	Title       *string `json:"title"       binding:"omitempty,max=200"`
	Author      *string `json:"author"      binding:"omitempty,max=200"`
	Description *string `json:"description" binding:"omitempty,max=2000"`
	Kind        *string `json:"kind"        binding:"omitempty,oneof=book article paper other"`
}

type MaterialResponse struct {
	ID          string    `json:"id"`
	GroupID     string    `json:"groupId"`
	Title       string    `json:"title"`
	Author      string    `json:"author"`
	Description string    `json:"description"`
	Kind        string    `json:"kind"`
	FileName    string    `json:"fileName"`
	FileSize    int64     `json:"fileSize"`
	ContentType string    `json:"contentType"`
	URL         string    `json:"url"` // public link to the PDF
	UploadedBy  string    `json:"uploadedBy"`
	IsMine      bool      `json:"isMine"`
	CanDelete   bool      `json:"canDelete"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func toResponse(m *Material, viewerID string, canManage bool, publicURL string) MaterialResponse {
	mine := m.AddedBy == viewerID
	return MaterialResponse{
		ID: m.ID, GroupID: m.GroupID, Title: m.Title, Author: m.Author, Description: m.Description,
		Kind: m.Kind, FileName: m.FileName, FileSize: m.FileSize, ContentType: m.ContentType,
		URL: publicURL, UploadedBy: m.AddedByName, IsMine: mine, CanDelete: mine || canManage,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}
