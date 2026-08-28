package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	cmdlinePath            = "/proc/cmdline"
	serialNumberCmdlineKey = "beanstack.serial"

	metadataBaseUrl        = "http://169.254.169.254"
	metadataDeadline       = 90 * time.Second
	metadataRetryInterval  = 2 * time.Second
	metadataRequestTimeout = 5 * time.Second
)

func readSerialNumber() (string, error) {
	raw, err := os.ReadFile(cmdlinePath)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", cmdlinePath, err)
	}

	prefix := serialNumberCmdlineKey + "="

	for _, field := range strings.Fields(string(raw)) {
		if !strings.HasPrefix(field, prefix) {
			continue
		}

		return strings.TrimPrefix(field, prefix), nil
	}

	return "", fmt.Errorf("no %s on the kernel cmdline", serialNumberCmdlineKey)
}

func fetchMetadata(serial string, resource string) (string, error) {
	url := fmt.Sprintf("%s/cloud-init/no-cloud/%s/%s", metadataBaseUrl, serial, resource)
	client := &http.Client{Timeout: metadataRequestTimeout}
	deadline := time.Now().Add(metadataDeadline)

	var lastErr error

	for {
		body, err := get(client, url)
		if err == nil {
			return body, nil
		}

		lastErr = err

		if time.Now().After(deadline) {
			return "", fmt.Errorf("fetching %s: %w", resource, lastErr)
		}

		time.Sleep(metadataRetryInterval)
	}
}

func get(client *http.Client, url string) (string, error) {
	response, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", fmt.Errorf("reading response body: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %s: %s", response.Status, bytes.TrimSpace(body))
	}

	return string(body), nil
}

func provision() {
	serialNumber, err := readSerialNumber()
	if err != nil {
		logf("provision: %v", err)
		return
	}

	userData, err := fetchMetadata(serialNumber, "user-data")
	if err != nil {
		logf("provision: %v", err)
		return
	}

	logf("provision: fetched %d bytes of user-data", len(userData))

	config, err := parseCloudConfig(userData)
	if err != nil {
		logf("provision: %v", err)
		return
	}

	applyCloudConfig(config)

	logf("provision: done")
}
