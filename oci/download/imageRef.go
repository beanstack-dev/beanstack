package download

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

type OciImageRef struct {
	scheme     string
	registry   string
	repository string
	tag        string
}

func (ref OciImageRef) String() string {
	return fmt.Sprintf("%s/%s:%s", ref.registry, ref.repository, ref.tag)
}

func (ref OciImageRef) GetScheme() string {
	return ref.scheme
}

func (ref OciImageRef) GetRegistry() string {
	return ref.registry
}

func (ref OciImageRef) GetRepository() string {
	return ref.repository
}

func (ref OciImageRef) GetTag() string {
	return ref.tag
}

func (ref OciImageRef) Hash() string {
	hasher := sha256.New()
	hasher.Write([]byte(ref.String()))

	return fmt.Sprintf("%x", hasher.Sum(nil))
}

func ParseImageRef(ref string) (OciImageRef, error) {
	var result OciImageRef

	result.tag = "latest"
	result.scheme = "https"

	if strings.Contains(ref, "://") {
		parts := strings.SplitN(ref, "://", 2)
		result.scheme = parts[0]
		ref = parts[1]
	}

	if result.scheme == "oci" {
		result.scheme = "https"
	}

	parts := strings.SplitN(ref, "/", 2)
	if len(parts) == 1 {
		result.registry = "registry-1.docker.io"
		result.repository = parts[0]
	} else {
		result.registry = parts[0]
		result.repository = parts[1]
	}

	if result.registry == "docker.io" {
		result.registry = "registry-1.docker.io"
	}

	if i := strings.Index(result.repository, ":"); i != -1 {
		result.tag = result.repository[i+1:]
		result.repository = result.repository[:i]
	}

	if !strings.Contains(result.repository, "/") {
		result.repository = "library/" + result.repository
	}

	return result, nil
}
