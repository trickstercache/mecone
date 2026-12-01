/*
 * Copyright 2026 The Trickster Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package target

import (
	"archive/tar"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/trickstercache/mecone/pkg/config"
)

const (
	// files written on this machine are read only by the proxy this user starts
	filePerm = 0o600
	dirPerm  = 0o750

	// containerFileMode lets a proxy read its configuration whichever user it runs as in a container
	containerFileMode = 0o644
	archiveRoot       = "/"
)

// rendered is one configuration file prepared for a target: where the target reads it from, and
// its content with every template expanded.
type rendered struct {
	target  string
	content []byte
}

// renderFiles prepares each file without writing anything. Target paths are resolved first, so a
// file's content can refer to ${CONFIG_FILE}, which names the first file the target reads.
func renderFiles(files []config.File, v Vars, baseDir string) ([]rendered, Vars, error) {
	if len(files) == none {
		return nil, v, nil
	}
	out := targetPaths(files, v)
	v.ConfigFile = out[none].target
	for i, f := range files {
		content, err := fileContent(f, baseDir)
		if err != nil {
			return nil, v, err
		}
		out[i].content = []byte(v.Expand(content))
	}
	return out, v, nil
}

func targetPaths(files []config.File, v Vars) []rendered {
	out := make([]rendered, len(files))
	for i, f := range files {
		out[i].target = v.Expand(f.Target)
		if !filepath.IsAbs(out[i].target) {
			out[i].target = filepath.Join(v.WorkDir, out[i].target)
		}
	}
	return out
}

// writeFiles puts rendered files on this machine, where a process started here reads them.
func writeFiles(files []rendered) error {
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f.target), dirPerm); err != nil {
			return err
		}
		if err := os.WriteFile(f.target, f.content, filePerm); err != nil {
			return err
		}
	}
	return nil
}

// archive packs rendered files as a tar stream rooted at /, the form in which they are copied
// into a container. Nothing is written on this machine, and inside the container each file is
// owned by root and readable by all, whatever this user's umask or the host's file sharing does.
func archive(files []rendered, now time.Time) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, f := range files {
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     strings.TrimPrefix(f.target, archiveRoot),
			Mode:     containerFileMode,
			Size:     int64(len(f.content)),
			ModTime:  now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if _, err := tw.Write(f.content); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fileContent(f config.File, baseDir string) (string, error) {
	if f.Source == unset {
		return f.Content, nil
	}
	b, err := readSource(filepath.Join(baseDir, f.Source))
	if err != nil {
		return unset, fmt.Errorf("reading %s: %w", f.Source, err)
	}
	return string(b), nil
}

func readSource(path string) ([]byte, error) {
	src, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = src.Close() }()
	return io.ReadAll(src)
}

// workDir creates the directory holding a target's rendered files and its removal function.
func workDir(name string) (string, func(), error) {
	dir, err := os.MkdirTemp(unset, "mecone-"+name+"-")
	if err != nil {
		return unset, nil, err
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}
