// Package modelcatalog describes pinned, locally supported embedding bundles.
package modelcatalog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Model struct {
	ID               string  `json:"id"`
	Publisher        string  `json:"publisher"`
	Repo             string  `json:"repo"`
	Revision         string  `json:"revision"`
	ModelCard        string  `json:"model_card"`
	Purpose          string  `json:"purpose"`
	Languages        string  `json:"languages"`
	DType            string  `json:"dtype"`
	Dimensions       int     `json:"dimensions"`
	DefaultMinCosine float64 `json:"default_min_cosine"`
	Bytes            int64   `json:"bytes"`
	Installed        bool    `json:"installed"`
	Path             string  `json:"path,omitempty"`
	Problem          string  `json:"problem,omitempty"`
}

// The loader consumes exactly these files. Neither a repository nor an HTTP
// response gets to supply a local filename.
var filenames = [...]string{"config.json", "tokenizer.json", "model.safetensors"}

type pin struct {
	size int64
	hash string
}

type entry struct {
	Model
	files [len(filenames)]pin
}

// MultilingualMinCosine was selected on the original retrieval fixture.
const MultilingualMinCosine = 0.15

var multilingual = entry{
	Model: Model{
		ID: "blink-multilingual", Repo: "minishlab/blink-multilingual-64M-int8",
		Revision:  "de97a396996d93b039aa48463ab34f5459657529",
		Purpose:   "Model2Vec semantic retrieval and sentence similarity",
		Languages: "Multilingual (100+ languages, including English and Portuguese)",
		DType:     "int8", Dimensions: 256, DefaultMinCosine: MultilingualMinCosine,
	},
	files: [...]pin{
		{84, "07b3e49b8367ff035905f8aafeddbcdaad03199e56611158ba1fc68f619f5387"},
		{7417320, "5aaf584e194ef973233f483a720bfd9b2d8298690c6958bdded99bc2e3b4c4a2"},
		{64000088, "728507cfe6788644c6186c18d883c3804468cd14fa317d938a596c12b34df88d"},
	},
}

var english = entry{
	Model: Model{
		ID: "blink-english", Repo: "minishlab/blink-8M-int8",
		Revision:  "77b76fc18377f652b55eced0e361fe17f72ea71d",
		Purpose:   "Model2Vec semantic retrieval and sentence similarity",
		Languages: "English",
		DType:     "int8", Dimensions: 256, DefaultMinCosine: 0.20,
	},
	files: [...]pin{
		{197, "62ab74f172a3f39c4810a3baa0c82513b68fa5fa4efdc53fa94a8285b28447f7"},
		{718504, "37cd76732f3877bd1863b9dbc209984ebd70f8361e4e322f8d06426848e0ced1"},
		{7680088, "3d6747b061a4997f761821afeb3557432d4427bd7905390ebf2da58a1d31af36"},
	},
}

var codeBlink = entry{
	Model: Model{
		ID: "blink-code", Repo: "minishlab/blink-code-16M-int8",
		Revision:  "fab6ed20c9564d7c2b285cabcb977b21544bcd2c",
		Purpose:   "Model2Vec source code retrieval by identifier or description",
		Languages: "Source code",
		DType:     "int8", Dimensions: 256, DefaultMinCosine: 0.20,
	},
	files: [...]pin{
		{86, "829feadfefd9a20c0b23995cbc0d946b49c9b52f055580576d9f305facc55280"},
		{1565224, "e045b2a8f3fefb32d2a3e3a0b50ef7c9bfa019387513d80cbb17bc4368d964d1"},
		{16000088, "afaf3ca9c7b23fe7f15f2b815b3c506f2aa2440c0d0482a2d5c2e453c09aa625"},
	},
}

// A Store shares a caller-supplied model directory across projects.
type Store struct {
	dir     string
	entries []entry
	client  *http.Client
}

var builtins = []entry{multilingual, english, codeBlink}

// LocalCutoff recognizes the bytes consumed by the Blink loader at any path.
// A path cannot disambiguate revisions with identical bytes and different defaults.
func LocalCutoff(hashes [len(filenames)][sha256.Size]byte) *float64 {
	var cutoff *float64
	for _, e := range builtins {
		if !e.matches(hashes) {
			continue
		}
		if cutoff != nil && *cutoff != e.DefaultMinCosine {
			return nil
		}
		cutoff = &e.DefaultMinCosine
	}
	return cutoff
}

func (e entry) matches(hashes [len(filenames)][sha256.Size]byte) bool {
	for i, f := range e.files {
		if hex.EncodeToString(hashes[i][:]) != f.hash {
			return false
		}
	}
	return true
}

func New(dir string) *Store {
	return &Store{dir: dir, entries: builtins, client: &http.Client{
		Timeout: 15 * time.Minute, CheckRedirect: checkRedirect,
	}}
}

var (
	component = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)
	commit    = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func (e entry) location(root string) (string, error) {
	owner, repo, _ := strings.Cut(e.Repo, "/")
	if !component.MatchString(e.ID) || !component.MatchString(owner) ||
		!component.MatchString(repo) || !commit.MatchString(e.Revision) {
		return "", errors.New("invalid model ID, repository or pinned revision in catalog")
	}
	if !filepath.IsAbs(root) {
		return "", errors.New("the models directory must be absolute")
	}
	parent := filepath.Join(root, e.ID)
	for _, dir := range []string{root, parent} {
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("%s must be a real directory", dir)
		}
	}
	return filepath.Join(parent, e.Revision), nil
}

func (e entry) describe() Model {
	m := e.Model
	m.Publisher, _, _ = strings.Cut(m.Repo, "/")
	m.ModelCard = "https://huggingface.co/" + m.Repo + "/blob/" + m.Revision + "/README.md"
	for _, f := range e.files {
		m.Bytes += f.size
	}
	return m
}

func (s *Store) Search(term string) ([]Model, error) { return s.models(term, false) }
func (s *Store) List() ([]Model, error)              { return s.models("", true) }

// Bundle identifies the expected on-disk path even when the revision is missing.
type Bundle struct {
	Path  string
	entry entry
}

// Resolve accepts a catalog alias or repository. An empty revision selects the catalog pin.
func (s *Store) Resolve(id, revision string) (Bundle, error) {
	for _, e := range s.entries {
		if !strings.EqualFold(id, e.ID) && !strings.EqualFold(id, e.Repo) {
			continue
		}
		if revision != "" && revision != e.Revision {
			continue
		}
		path, err := e.location(s.dir)
		return Bundle{Path: path, entry: e}, err
	}
	return Bundle{}, fmt.Errorf("unknown model %q at revision %q. Use bigbrain model search", id, revision)
}

func (b Bundle) Inspect() (Model, error) {
	m, err := b.entry.inspect(b.Path)
	m.Path = b.Path
	return m, err
}

// CheckStorePath revalidates the store ancestors before reusing verified model bytes.
func (b Bundle) CheckStorePath() error {
	return trustedModelPath(filepath.Dir(b.Path), false)
}

func (s *Store) models(term string, installedOnly bool) ([]Model, error) {
	result := []Model{}
	for _, e := range s.entries {
		keywords := strings.ToLower(strings.Join([]string{e.ID, e.Repo, e.Purpose, e.Languages, e.DType}, " "))
		match := true
		for _, word := range strings.Fields(strings.ToLower(term)) {
			if !strings.Contains(keywords, word) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		path, err := e.location(s.dir)
		if err != nil {
			return nil, err
		}
		m, err := e.inspect(path)
		if err != nil {
			return nil, err
		}
		if !installedOnly || m.Installed {
			result = append(result, m)
		}
	}
	return result, nil
}

// Only the final revision path is visible. Its pinned bytes establish the
// same identity checked by the native loader at publication.
func (e entry) inspect(path string) (Model, error) {
	if err := trustedModelPath(filepath.Dir(path), false); err != nil {
		return Model{}, err
	}
	m := e.describe()
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return Model{}, err
	}
	m.Path = path
	if !info.IsDir() {
		m.Problem = fmt.Sprintf("%s must be a directory", path)
		return m, nil
	}
	err = e.verify(path)
	switch {
	case errors.Is(err, errInvalidBundle):
		m.Problem = err.Error()
	case err != nil:
		return Model{}, err
	default:
		m.Installed = true
	}
	return m, nil
}

// Metadata describes a resolved catalog revision without inspecting its files.
func (b Bundle) Metadata() Model { return b.entry.Model }

// LocalIdentity identifies a local Blink bundle only if its bytes identify a
// unique catalog revision. The cutoff can still be shared by multiple releases.
func LocalIdentity(hashes [len(filenames)][sha256.Size]byte) *Model {
	var match *Model
	for _, e := range builtins {
		if e.matches(hashes) {
			if match != nil {
				return nil
			}
			match = &e.Model
		}
	}
	return match
}
