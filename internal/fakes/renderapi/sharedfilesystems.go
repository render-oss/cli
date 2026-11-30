package renderapi

import (
	"net/http"
	"time"

	"github.com/render-oss/cli/pkg/client"
	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
)

// NewSharedFilesystem returns a SharedFilesystem with defaults for any
// zero-value fields.
func NewSharedFilesystem(fs sharedfilesystemsclient.SharedFilesystem) *sharedfilesystemsclient.SharedFilesystem {
	if fs.Id == "" {
		fs.Id = "sfs-cph1rs3idesc73a2b2mg"
	}
	if fs.Name == "" {
		fs.Name = "data"
	}
	if fs.Region == "" {
		fs.Region = "oregon"
	}
	if fs.CreatedAt.IsZero() {
		fs.CreatedAt = time.Now()
	}
	return &fs
}

// registerSharedFilesystemRoutes wires GET /shared-filesystems, which returns
// the filesystems for exactly one ownerId.
func registerSharedFilesystemRoutes(mux *http.ServeMux, s *Server, record func(*http.Request)) {
	mux.HandleFunc("GET /shared-filesystems", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		ownerIDs := queryListValues(r, "ownerId")
		if len(ownerIDs) != 1 {
			message := "exactly one ownerId is required"
			writeJSON(w, http.StatusBadRequest, client.Error{Message: &message})
			return
		}
		ownerID := ownerIDs[0]
		if _, ok := s.ownerByID(ownerID); !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		result := make([]sharedfilesystemsclient.SharedFilesystem, 0, len(s.SharedFilesystems.Instances))
		for _, fs := range s.SharedFilesystems.Instances {
			if fs.OwnerId == ownerID {
				result = append(result, *fs)
			}
		}
		writeJSON(w, http.StatusOK, result)
	})
}
