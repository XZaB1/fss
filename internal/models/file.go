package models

import "time"

type FileMeta struct {
	ID               int64     `json:"id"`
	OriginalFileName string    `json:"fileName"`
	StoredFileName   string    `json:"-"`
	FileSize         int64     `json:"fileSize"`
	MimeType         string    `json:"mimeType"`
	UploadDate       time.Time `json:"uploadDate"`
}