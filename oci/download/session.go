package download

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/opencontainers/go-digest"
	ociSpecs "github.com/opencontainers/image-spec/specs-go/v1"
)

type Logger interface {
	Debugf(format string, args ...any)
}

type Session struct {
	logger   Logger
	client   *http.Client
	imageRef OciImageRef
	token    string
	os       string
	arch     string
}

type SessionOptions struct {
	client *http.Client
	os     string
	arch   string
}

type SessionOption func(*SessionOptions)

func WithClient(client *http.Client) SessionOption {
	return func(opts *SessionOptions) {
		opts.client = client
	}
}

func WithOsArch(os string, arch string) SessionOption {
	return func(opts *SessionOptions) {
		opts.os = os
		opts.arch = arch
	}
}

func NewSession(ctx context.Context, imageRef OciImageRef, logger Logger, opts ...SessionOption) (*Session, error) {
	options := SessionOptions{
		client: http.DefaultClient,
		os:     "linux",
		arch:   "amd64",
	}

	for _, opt := range opts {
		opt(&options)
	}

	session := &Session{
		logger:   logger,
		client:   options.client,
		imageRef: imageRef,
		os:       options.os,
		arch:     options.arch,
	}

	v2Endpoint := fmt.Sprintf("%s://%s/v2/", imageRef.GetScheme(), imageRef.GetRegistry())

	v2Request, err := http.NewRequestWithContext(ctx, http.MethodHead, v2Endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("creating registry probe request: %w", err)
	}

	resp, err := session.client.Do(v2Request)
	if err != nil {
		return nil, fmt.Errorf("authenticating to registry: %w", err)
	}
	defer session.closeBody(resp)

	if resp.StatusCode == http.StatusUnauthorized {
		authHeader, err := ParseAuthenticateHeader(resp.Header.Get("WWW-Authenticate"))
		if err != nil {
			return nil, fmt.Errorf("parsing www-authenticate header: %w", err)
		}

		authHeader.scope = fmt.Sprintf("repository:%s:pull", imageRef.GetRepository())

		tokenURL, err := authHeader.TokenURL()
		if err != nil {
			return nil, fmt.Errorf("generating token url: %w", err)
		}

		tokenRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL, nil)
		if err != nil {
			return nil, fmt.Errorf("creating token request: %w", err)
		}

		tokenRequest.Header.Set("Accept", "application/json")

		tokenResponse, err := session.client.Do(tokenRequest)
		if err != nil {
			return nil, fmt.Errorf("requesting token: %w", err)
		}
		defer session.closeBody(tokenResponse)

		if tokenResponse.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("requesting token: unexpected status code %d", tokenResponse.StatusCode)
		}

		var token struct {
			Token string `json:"token"`
		}

		if err := json.NewDecoder(tokenResponse.Body).Decode(&token); err != nil {
			return nil, fmt.Errorf("decoding token response: %w", err)
		}

		session.token = token.Token
	}

	return session, nil
}

func (s *Session) do(req *http.Request) (*http.Response, error) {
	if s.token != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.token))
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		var msg string

		if resp.ContentLength > 0 {
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				s.closeBody(resp)
				return nil, fmt.Errorf("reading response body: %w", err)
			}

			msg = string(body)
		}

		s.closeBody(resp)

		return nil, fmt.Errorf("request failed with status code %d: %s", resp.StatusCode, msg)
	}

	return resp, nil
}

func (s *Session) FetchLayer(ctx context.Context, digest digest.Digest, mediaType string) (io.ReadCloser, error) {
	layerURL := fmt.Sprintf("%s://%s/v2/%s/blobs/%s", s.imageRef.GetScheme(), s.imageRef.GetRegistry(), s.imageRef.GetRepository(), digest.String())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, layerURL, nil)
	if err != nil {
		return nil, fmt.Errorf("creating layer request: %w", err)
	}

	resp, err := s.do(req)
	if err != nil {
		return nil, fmt.Errorf("requesting layer url: %w", err)
	}

	result := resp.Body
	if mediaType == "application/vnd.oci.image.layer.v1.tar+gzip" {
		result, err = gzip.NewReader(result)
		if err != nil {
			return nil, fmt.Errorf("creating gzip reader: %w", err)
		}
	}

	return result, nil
}

func (s *Session) FetchConfig(ctx context.Context, digest digest.Digest) (*ociSpecs.Image, error) {
	configURL := fmt.Sprintf("%s://%s/v2/%s/blobs/%s", s.imageRef.GetScheme(), s.imageRef.GetRegistry(), s.imageRef.GetRepository(), digest.String())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, configURL, nil)
	if err != nil {
		return nil, fmt.Errorf("creating config request: %w", err)
	}

	resp, err := s.do(req)
	if err != nil {
		return nil, fmt.Errorf("requesting config url: %w", err)
	}
	defer s.closeBody(resp)

	var config ociSpecs.Image
	if err := json.NewDecoder(resp.Body).Decode(&config); err != nil {
		return nil, fmt.Errorf("decoding config response: %w", err)
	}

	return &config, nil
}

func (s *Session) FetchManifest(ctx context.Context) (*ociSpecs.Manifest, []byte, error) {
	manifestURL := fmt.Sprintf("%s://%s/v2/%s/manifests/%s", s.imageRef.GetScheme(), s.imageRef.GetRegistry(), s.imageRef.GetRepository(), s.imageRef.GetTag())
	return s.fetchManifestInternal(ctx, manifestURL)
}

func (s *Session) fetchManifestInternal(ctx context.Context, manifestURL string) (*ociSpecs.Manifest, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("creating manifest request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json")
	req.Header.Add("Accept", "application/vnd.docker.distribution.manifest.v2+json")
	req.Header.Add("Accept", "application/vnd.oci.image.index.v1+json")

	resp, err := s.do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("requesting manifest url: %w", err)
	}
	defer s.closeBody(resp)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, fmt.Errorf("reading manifest response: %w", err)
	}

	sum := sha256.Sum256(body)
	computedHash := sum[:]

	contentType := resp.Header.Get("Content-Type")
	switch contentType {
	case "application/vnd.oci.image.manifest.v1+json", "application/vnd.docker.distribution.manifest.v2+json":
		var manifest ociSpecs.Manifest
		if err := json.NewDecoder(bytes.NewBuffer(body)).Decode(&manifest); err != nil {
			return nil, nil, fmt.Errorf("decoding manifest response: %w", err)
		}

		err = validateManifestDigests(&manifest)
		if err != nil {
			return nil, nil, err
		}

		return &manifest, computedHash, nil

	case "application/vnd.oci.image.index.v1+json":
		var index ociSpecs.Index
		if err := json.NewDecoder(bytes.NewBuffer(body)).Decode(&index); err != nil {
			return nil, nil, fmt.Errorf("decoding index response: %w", err)
		}

		for _, manifest := range index.Manifests {
			if manifest.Platform == nil {
				continue
			}

			if manifest.Platform.OS == s.os && manifest.Platform.Architecture == s.arch {
				err = manifest.Digest.Validate()
				if err != nil {
					return nil, nil, fmt.Errorf("invalid manifest digest %q in index: %w", manifest.Digest, err)
				}

				subManifestURL := fmt.Sprintf("%s://%s/v2/%s/manifests/%s", s.imageRef.GetScheme(), s.imageRef.GetRegistry(), s.imageRef.GetRepository(), manifest.Digest.String())

				return s.fetchManifestInternal(ctx, subManifestURL)
			}
		}

		return nil, nil, fmt.Errorf("no matching manifest found for os=%s arch=%s", s.os, s.arch)

	default:
		return nil, nil, fmt.Errorf("unsupported manifest content type: %s", contentType)
	}
}

func validateManifestDigests(manifest *ociSpecs.Manifest) error {
	err := manifest.Config.Digest.Validate()
	if err != nil {
		return fmt.Errorf("invalid config digest %q in manifest: %w", manifest.Config.Digest, err)
	}

	for _, layer := range manifest.Layers {
		err = layer.Digest.Validate()
		if err != nil {
			return fmt.Errorf("invalid layer digest %q in manifest: %w", layer.Digest, err)
		}
	}

	return nil
}

func (s *Session) closeBody(resp *http.Response) {
	err := resp.Body.Close()
	if err != nil {
		s.logger.Debugf("closing response body from %s: %s", resp.Request.URL, err)
	}
}
