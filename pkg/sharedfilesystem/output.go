package sharedfilesystem

import (
	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
)

type DeleteOut struct {
	Data *sharedfilesystemsclient.SharedFilesystem `json:"data"`
	Meta DeleteOutMeta                             `json:"meta"`
}

type DeleteOutMeta struct {
	Deleted bool   `json:"deleted"`
	Message string `json:"message,omitempty"`
}
