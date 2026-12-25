package middleware

import (
	"linked-clone/pkg/response"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// multipartOverhead leaves room for form fields and part headers.
const multipartOverhead = 1 << 20

func FileUploadMiddleware(maxFileSize int64, allowedTypes []string) gin.HandlerFunc {
	return gin.HandlerFunc(func(c *gin.Context) {

		if !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/form-data") {
			c.Next()
			return
		}

		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxFileSize+multipartOverhead)
		if err := c.Request.ParseMultipartForm(maxFileSize); err != nil {
			if strings.Contains(err.Error(), "request body too large") {
				response.Error(c, http.StatusRequestEntityTooLarge, "File too large", "File size exceeds maximum allowed size")
			} else {
				response.Error(c, http.StatusBadRequest, "Invalid multipart form", err.Error())
			}
			c.Abort()
			return
		}

		if c.Request.MultipartForm != nil && c.Request.MultipartForm.File != nil {
			for fieldName, files := range c.Request.MultipartForm.File {
				for _, fileHeader := range files {
					if fileHeader.Size > maxFileSize {
						response.Error(c, http.StatusRequestEntityTooLarge, "File too large", "File size exceeds maximum allowed size")
						c.Abort()
						return
					}
					if !isAllowedFileType(fileHeader.Filename, allowedTypes) {
						response.Error(c, http.StatusBadRequest, "Invalid file type",
							"File type not allowed for field: "+fieldName)
						c.Abort()
						return
					}
				}
			}
		}

		c.Next()
	})
}

func isAllowedFileType(filename string, allowedTypes []string) bool {
	if len(allowedTypes) == 0 {
		return true
	}

	filename = strings.ToLower(filename)
	for _, allowedType := range allowedTypes {
		if strings.HasSuffix(filename, strings.ToLower(allowedType)) {
			return true
		}
	}
	return false
}
