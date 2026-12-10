package pob

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"poe2filter/internal/datapack"
)

func DetectFolder() string {
	for _, root := range []string{os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if !filepath.IsAbs(root) {
			continue
		}
		for _, name := range []string{"Path of Building Community (PoE2)", "Path of Building (PoE2)", "Path of Building PoE2", "Path of Building-PoE2"} {
			dir := filepath.Join(root, name)
			if _, err := os.Stat(filepath.Join(dir, "lua51.dll")); err == nil {
				return dir
			}
		}
	}
	return ""
}

type Client struct {
	mu            sync.Mutex
	cmd           *exec.Cmd
	input         io.WriteCloser
	output        *json.Decoder
	folder, build string
	modified      time.Time
}

func (c *Client) stop() {
	if c.cmd != nil {
		c.cmd.Process.Kill()
		c.input.Close()
		c.cmd.Wait()
		c.cmd = nil
	}
}
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stop()
}

func (c *Client) Compare(folder, build, item, skill string) (*Result, error) {
	return c.request(folder, build, Request{Item: item, Skill: skill})
}
func (c *Client) request(folder, build string, req Request) (*Result, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	info, err := os.Stat(build)
	if err != nil {
		c.stop()
		return nil, fmt.Errorf("PoB build file: %w", err)
	}
	if folder == "" {
		folder = DetectFolder()
	}
	if folder == "" || !filepath.IsAbs(folder) {
		return nil, errors.New("PoB installation missing")
	}
	build, err = filepath.Abs(build)
	if err != nil {
		return nil, err
	}
	if c.cmd == nil || c.folder != folder || c.build != build || !c.modified.Equal(info.ModTime()) {
		c.stop()
		if _, err = os.Stat(filepath.Join(folder, "lua51.dll")); err != nil {
			return nil, fmt.Errorf("PoB installation missing: %w", err)
		}
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		cmd := exec.Command(exe, "--pob-worker", build)
		cmd.Dir = folder
		cmd.Env = append(os.Environ(), "OPENPOE2_WORKER_PACK="+datapack.WorkerPath())
		input, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		output, err := cmd.StdoutPipe()
		if err != nil {
			input.Close()
			return nil, err
		}
		if err = cmd.Start(); err != nil {
			input.Close()
			output.Close()
			return nil, err
		}
		c.cmd, c.input, c.output = cmd, input, json.NewDecoder(output)
		c.folder, c.build, c.modified = folder, build, info.ModTime()
	}
	// Closing the process on timeout releases blocked pipe reads and writes.
	done := make(chan error, 1)
	var res reply
	go func() {
		err := json.NewEncoder(c.input).Encode(req)
		if err == nil {
			err = c.output.Decode(&res)
		}
		done <- err
	}()
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	select {
	case err = <-done:
	case <-timer.C:
		c.stop()
		<-done
		return nil, errors.New("PoB worker timed out")
	}
	if err != nil {
		c.stop()
		return nil, fmt.Errorf("PoB worker: %w", err)
	}
	if res.Error != "" {
		c.stop()
		return nil, errors.New(res.Error)
	}
	if res.Result == nil {
		c.stop()
		return nil, errors.New("empty PoB response")
	}
	return res.Result, nil
}
