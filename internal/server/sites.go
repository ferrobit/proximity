package server

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"

	"proximity/internal/config"
	"proximity/internal/sites"
)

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
func (server *Server) checkStatic(outbound *config.Outbound) error {
	if outbound.Static == nil {
		return nil
	}
	for _, site := range outbound.Static.Sites {
		for index := range site.Files {
			file := &site.Files[index]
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
	}
	return nil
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
