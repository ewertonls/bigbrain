package modelsettings

import (
	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Describe resolves saved intent without consulting a process's embedding
// overrides or opening model files. Both the viewer and daemon use this snapshot.
func (s Settings) Describe(scope string) (protocol.ModelConfiguration, *modelcatalog.Bundle, error) {
	ref, source := s.Selection(scope)
	cutoff, cutoffSource := s.Cutoff(scope)
	dir, dirSource, err := s.ModelsDirectory()
	c := protocol.ModelConfiguration{
		Model:           protocol.ModelIdentity{Source: source, ID: ref.ID, Revision: ref.Revision},
		ModelsDirectory: dir, DirectorySource: dirSource, MinCosine: cutoff, CutoffSource: cutoffSource,
		VectorEnabled: true, VectorSource: "default", State: "unconfigured",
	}
	if ref.ID != "" {
		c.Model.IdentitySource = source
	}
	if err != nil || ref.ID == "" {
		return c, nil, err
	}
	b, err := modelcatalog.New(dir).Resolve(ref.ID, ref.Revision)
	if err != nil {
		return c, nil, err
	}
	m := b.Metadata()
	c.Model = protocol.ModelIdentity{Source: source, IdentitySource: "catalog", PathSource: dirSource, ID: m.ID, Repo: m.Repo, Revision: m.Revision, Format: "blink", Path: b.Path}
	if cutoff == nil {
		c.MinCosine, c.CutoffSource = &m.DefaultMinCosine, "catalog"
	}
	return c, &b, nil
}
