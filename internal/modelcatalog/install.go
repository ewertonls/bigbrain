package modelcatalog

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ewertonls/bigbrain/internal/blink"
	"golang.org/x/sys/unix"
)

type Progress struct {
	Phase, File     string
	Received, Total int64
}

func (s *Store) Install(ctx context.Context, id string, report func(Progress)) (Model, error) {
	for _, e := range s.entries {
		if strings.EqualFold(id, e.ID) || strings.EqualFold(id, e.Repo) {
			return s.install(ctx, e, report)
		}
	}
	return Model{}, fmt.Errorf("unknown model %q. Use bigbrain model search to find an ID", id)
}

func (s *Store) install(ctx context.Context, e entry, report func(Progress)) (Model, error) {
	path, err := e.location(s.dir)
	if err != nil {
		return Model{}, err
	}
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return Model{}, err
	}
	// Every installer opens the same stable directory inode. The OS releases
	// its lock on exit, even if the process dies during a transfer.
	lock, err := os.OpenFile(parent, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return Model{}, err
	}
	defer lock.Close()
	if report == nil {
		report = func(Progress) {}
	}
	total := e.describe().Bytes
	if err := lockInstall(ctx, lock, func() { report(Progress{Phase: "waiting", Total: total}) }); err != nil {
		return Model{}, err
	}
	m := e.inspect(path)
	if err := ctx.Err(); err != nil {
		return Model{}, err
	}
	if m.Installed {
		return m, nil
	}
	if m.Problem != "" {
		return Model{}, fmt.Errorf("existing bundle %s: %s. Move it aside before reinstalling", path, m.Problem)
	}

	// The locked revision owns this staging name. Reclaim it after a killed
	// process and publish with rename(2) directly to the final pathname.
	stage := filepath.Join(parent, "."+e.Revision+".partial")
	if err := os.RemoveAll(stage); err != nil {
		return Model{}, err
	}
	if err := os.Mkdir(stage, 0700); err != nil {
		return Model{}, err
	}
	defer os.RemoveAll(stage)
	var received int64
	for i, name := range filenames {
		p := Progress{Phase: "downloading", File: name, Received: received, Total: total}
		report(p)
		source := "https://huggingface.co/" + e.Repo + "/resolve/" + e.Revision + "/" + name
		err := fetch(ctx, s.client, source, filepath.Join(stage, name), e.files[i].size, func(n int64) {
			p.Received = received + n
			report(p)
		})
		if err != nil {
			return Model{}, fmt.Errorf("%s: %w", name, err)
		}
		received += e.files[i].size
	}
	report(Progress{Phase: "verifying", Received: received, Total: total})
	if err := e.verify(stage); err != nil {
		return Model{}, err
	}
	if _, err := blink.Load(stage); err != nil {
		return Model{}, fmt.Errorf("native Blink loader: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Model{}, err
	}
	if err := os.Rename(stage, path); err != nil {
		return Model{}, err
	}
	m.Installed, m.Path = true, path
	return m, nil
}

func lockInstall(ctx context.Context, file *os.File, waiting func()) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if !errors.Is(err, unix.EWOULDBLOCK) {
			return err
		}
		if waiting != nil {
			waiting()
			waiting = nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	host := strings.ToLower(u.Hostname())
	trusted := host == "huggingface.co" || strings.HasSuffix(host, ".cdn.hf.co") ||
		host == "cdn-lfs.huggingface.co" || host == "cdn-lfs-us-1.hf.co" || host == "cdn-lfs-eu-1.hf.co" ||
		host == "cas-bridge.xethub.hf.co" || host == "cas-bridge.xethub-eu.hf.co"
	if u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") || !trusted {
		return fmt.Errorf("untrusted model download redirect to %q", host)
	}
	if len(via) >= 10 {
		return errors.New("too many model download redirects")
	}
	return nil
}

func fetch(ctx context.Context, client *http.Client, source, path string, size int64, progress func(int64)) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		// A transport error can include the CDN's entire signed URL.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			if target, parseErr := url.Parse(uerr.URL); parseErr == nil && target.Hostname() != "" {
				return fmt.Errorf("%s: %w", target.Hostname(), uerr.Err)
			}
			return uerr.Err
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned HTTP %d", resp.Request.URL.Hostname(), resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != size {
		return fmt.Errorf("expected %d bytes, server declared %d", size, resp.ContentLength)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	for n := int64(0); n < size; {
		count, err := io.CopyN(file, resp.Body, min(size-n, 1<<20))
		n += count
		progress(n)
		if err != nil {
			return fmt.Errorf("received %d of %d bytes: %w", n, size, err)
		}
	}
	if n, err := io.CopyN(io.Discard, resp.Body, 1); n != 0 || err != io.EOF {
		if err != nil {
			return err
		}
		return fmt.Errorf("body exceeds %d bytes", size)
	}
	return nil
}

func (e entry) verify(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for i, name := range filenames {
		if err := verifyFile(filepath.Join(dir, name), e.files[i]); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if len(entries) != len(filenames) {
		return errors.New("unexpected files in the model revision directory")
	}
	return nil
}

func verifyFile(path string, expected pin) error {
	file, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != expected.size {
		return fmt.Errorf("expected a regular file of %d bytes", expected.size)
	}
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != expected.hash {
		return errors.New("SHA-256 mismatch")
	}
	return nil
}
