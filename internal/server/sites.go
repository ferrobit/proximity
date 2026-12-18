package server

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strings"

	"proximity/internal/config"
	"proximity/internal/sites"
)

type staticView struct {
	config.Static
	Statistics sites.Statistics `json:"statistics"`
	Route      *config.Route    `json:"route"`
}

type storedFile struct {
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

func (server *Server) uploadStatic(request *http.Request, _ session) (any, error) {
	hash, size, err := server.sites.Store(http.MaxBytesReader(nil, request.Body,
		sites.MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	return storedFile{Hash: hash, Size: size}, nil
}

func (server *Server) downloadStatic(request *http.Request, _ session) (any, error) {
	hash := request.PathValue("hash")
	data, err := server.sites.Read(hash)
	if os.IsNotExist(err) {
		return nil, fail(http.StatusNotFound, "file '%v' does not exist", hash)
	} else if err != nil {
		return nil, err
	}
	return attachment{name: hash, kind: "application/octet-stream", data: data}, nil
}

func (server *Server) staticAuthority(_ *http.Request, _ session) (any, error) {
	data, err := server.sites.Authority()
	if err != nil {
		return nil, err
	}
	return attachment{name: "proximity-static-ca.crt", kind: "application/x-x509-ca-cert",
		data: data}, nil
}

// NOTE: The size of a file is taken from the store, not from the request: the list in the UI
// and the Content-Length of a response with an own status rely on it.
func (server *Server) checkStatic(static *config.Static) error {
	for index := range static.Files {
		file := &static.Files[index]
		if !config.IsStaticHash(file.Hash) {
			return fmt.Errorf("invalid content hash of '%v'", file.Path)
		}
		body, err := server.sites.Open(file.Hash)
		if err != nil {
			return fmt.Errorf("body of '%v' does not exist: upload the file again", file.Path)
		}
		info, err := body.Stat()
		body.Close()
		if err != nil {
			return fmt.Errorf("failed to check body of '%v': %w", file.Path, err)
		}
		file.Size = info.Size()
	}
	return nil
}

func (server *Server) getStatics(_ *http.Request, _ session) (any, error) {
	snapshot, statistics := server.store.Snapshot(), server.sites.Statistics()
	result := []staticView{}
	for _, static := range snapshot.Statics {
		view := staticView{Static: static, Statistics: statistics[static.ID]}
		for _, route := range snapshot.Routes {
			if route.Provided == static.ID {
				view.Route = &route
			}
		}
		result = append(result, view)
	}
	return map[string]any{"statics": result}, nil
}

func (server *Server) addStatic(request *http.Request, _ session) (any, error) {
	body, result := config.Static{Enabled: true}, config.Static{}
	if err := decode(request, &body); err != nil {
		return nil, err
	} else if err = server.checkStatic(&body); err != nil {
		return nil, err
	} else if err = server.store.Update(func(config *config.Config) error {
		var err error
		result, err = config.AddStatic(body)
		return err
	}); err != nil {
		return nil, err
	}
	return result, nil
}

func (server *Server) updateStatic(request *http.Request, _ session) (any, error) {
	body, id := config.Static{}, request.PathValue("id")
	if err := decode(request, &body); err != nil {
		return nil, err
	} else if err = server.checkStatic(&body); err != nil {
		return nil, err
	}
	return body, server.store.Update(func(config *config.Config) error {
		if err := config.UpdateStatic(id, body); err != nil {
			return err
		} else if renamed := strings.TrimSpace(body.ID); renamed != "" {
			server.sites.Rename(id, renamed)
		}
		return nil
	})
}

func (server *Server) removeStatic(request *http.Request, _ session) (any, error) {
	return map[string]bool{"ok": true}, server.store.Update(func(config *config.Config) error {
		return config.RemoveStatic(request.PathValue("id"))
	})
}

func (server *Server) moveStatic(request *http.Request, _ session) (any, error) {
	body := moveRequest{}
	if err := decode(request, &body); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, server.store.Update(func(config *config.Config) error {
		return config.MoveStatic(request.PathValue("id"), body.Delta)
	})
}

func (server *Server) clearStatistics(request *http.Request, current session) (any, error) {
	id, snapshot := request.PathValue("id"), server.store.Snapshot()
	if _, found := snapshot.FindStatic(id); !found {
		return nil, fail(http.StatusNotFound, "site '%v' does not exist", id)
	}
	server.sites.ClearStatistics(id)
	server.options.Logf("site '%v': request counters cleared by '%v'", id, current.user.Name)
	return map[string]bool{"ok": true}, nil
}

func (server *Server) exportStatic(hashes []string) (map[string]string, error) {
	result := map[string]string{}
	for _, hash := range hashes {
		data, err := server.sites.Read(hash)
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, fmt.Errorf("failed to read file '%v' of static sites: %w", hash, err)
		}
		result[hash] = base64.StdEncoding.EncodeToString(data)
	}
	return result, nil
}

func (server *Server) importStatic(files map[string]string) error {
	for hash, encoded := range files {
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return fmt.Errorf("failed to decode file '%v' of static sites: %w", hash, err)
		}
		stored, _, err := server.sites.Store(bytes.NewReader(data))
		if err != nil {
			return err
		} else if stored != hash {
			return fmt.Errorf("file '%v' of static sites is damaged", hash)
		}
	}
	return nil
}
