package renderapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/render-oss/cli/pkg/client"
	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
)

const ErrorCodeSharedFilesystemInUse = "shared_filesystem_in_use"

type SharedFilesystemResource struct {
	Resource[*sharedfilesystemsclient.SharedFilesystem]
	errorQueue []int
	InUse      map[string]bool
}

func (r *SharedFilesystemResource) RespondWith(status int) {
	r.errorQueue = append(r.errorQueue, status)
}

func (r *SharedFilesystemResource) nextError() (int, bool) {
	if len(r.errorQueue) == 0 {
		return 0, false
	}
	status := r.errorQueue[0]
	r.errorQueue = r.errorQueue[1:]
	return status, true
}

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

// registerSharedFilesystemRoutes mirrors the API endpoints for /shared-filesystems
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

	mux.HandleFunc("POST /shared-filesystems", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		if status, hasError := s.SharedFilesystems.nextError(); hasError {
			w.WriteHeader(status)
			return
		}
		var body sharedfilesystemsclient.SharedFilesystemPOST
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid body", "")
			return
		}
		if body.Name == "" {
			writeAPIError(w, http.StatusBadRequest, "name is required", "")
			return
		}
		if _, ok := s.ownerByID(body.OwnerId); !ok {
			writeAPIError(w, http.StatusNotFound, "owner not found", "")
			return
		}
		for _, fs := range s.SharedFilesystems.Instances {
			if fs.OwnerId != body.OwnerId || fs.Name != body.Name {
				continue
			}
			if fs.Region != "oregon" {
				writeAPIError(w, http.StatusConflict, "shared filesystem exists in a different region", "")
				return
			}
			writeJSON(w, http.StatusOK, *fs)
			return
		}
		fs := s.SharedFilesystems.Add(NewSharedFilesystem(sharedfilesystemsclient.SharedFilesystem{
			Id:      fmt.Sprintf("sfs-fake%016d", len(s.SharedFilesystems.Instances)+1),
			OwnerId: body.OwnerId,
			Name:    body.Name,
		}))
		writeJSON(w, http.StatusCreated, *fs)
	})
	mux.HandleFunc("DELETE /shared-filesystems/{sharedFilesystemId}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		if status, hasError := s.SharedFilesystems.nextError(); hasError {
			w.WriteHeader(status)
			return
		}
		id := r.PathValue("sharedFilesystemId")
		idx := slices.IndexFunc(s.SharedFilesystems.Instances, func(fs *sharedfilesystemsclient.SharedFilesystem) bool {
			return fs.Id == id
		})
		if idx == -1 {
			writeAPIError(w, http.StatusNotFound, "shared filesystem not found", "")
			return
		}
		if s.SharedFilesystems.InUse[id] {
			writeAPIError(w, http.StatusConflict,
				"shared filesystem is mounted by a sandbox that has not ended; terminate those sandboxes before deleting it",
				ErrorCodeSharedFilesystemInUse)
			return
		}
		s.SharedFilesystems.Instances = slices.Delete(s.SharedFilesystems.Instances, idx, idx+1)
		w.WriteHeader(http.StatusNoContent)
	})
}
