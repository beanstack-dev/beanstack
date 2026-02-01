package images

import (
	"crypto/sha256"
	"fmt"
)

type Source interface {
	GetRef() string
	GetRefHash() string
	GetSourceType() string
}

type LocalSource struct {
	path string
}

func NewLocalSource(path string) *LocalSource {
	return &LocalSource{
		path: path,
	}
}

func (s *LocalSource) GetRef() string {
	return s.path
}

func (s *LocalSource) GetRefHash() string {
	return hashString(s.path)
}

func (s *LocalSource) GetSourceType() string {
	return "local"
}

type RemoteSource struct {
	url string
}

func NewRemoteSource(url string) *RemoteSource {
	return &RemoteSource{
		url: url,
	}
}

func (s *RemoteSource) GetRef() string {
	return s.url
}

func (s *RemoteSource) GetRefHash() string {
	return hashString(s.url)
}

func (s *RemoteSource) GetSourceType() string {
	return "remote"
}

type OciSource struct {
	ref string
}

func NewOciSource(ref string) *OciSource {
	return &OciSource{
		ref: ref,
	}
}

func (s *OciSource) GetRef() string {
	return s.ref
}

func (s *OciSource) GetSourceType() string {
	return "oci"
}

func (s *OciSource) GetRefHash() string {
	return hashString(s.ref)
}

func hashString(s string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))
}
