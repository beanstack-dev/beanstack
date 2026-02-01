package images

type Source interface {
	GetRef() string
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
