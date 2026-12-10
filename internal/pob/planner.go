package pob

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

func (c *Client) ExportPlanner(folder, build string) (json.RawMessage, error) {
	r, err := c.request(folder, build, Request{Planner: true})
	if err != nil {
		return nil, err
	}
	return json.RawMessage(r.Planner), nil
}

func WritePlanner(dir string, data json.RawMessage) (string, error) {
	var header struct{ Name string }
	if err := json.Unmarshal(data, &header); err != nil {
		return "", err
	}
	if header.Name == "" {
		return "", errors.New("planner export has no name")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	// The game reads the build name from JSON. A unique filename also protects
	// earlier exports and the player's own planner files.
	f, err := os.CreateTemp(dir, "OpenPoE2-Overlay-KR-*.build")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return filepath.Clean(f.Name()), nil
}
