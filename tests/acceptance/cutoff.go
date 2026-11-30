package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/ewertonls/bigbrain/internal/modelcatalog"
	"github.com/ewertonls/bigbrain/internal/protocol"
)

// Keep no-answer controls separate from the historical expected-source fixtures.
type cutoffFixture struct {
	memoryFixture
	byID        map[string]evaluationMemory
	associative map[string]map[string]string // all visible control candidates by query and ID
}

func readFixture(path string, dst any) {
	data, err := os.ReadFile(path)
	check(err)
	check(json.Unmarshal(data, dst))
}

func seedCutoffFixture(c cli, path string, controls []string) cutoffFixture {
	var f cutoffFixture
	readFixture(path, &f.memoryFixture)
	require(f.Limit == 3, "expected top-three fixture")
	memories, ids := f.seed(c)
	f.byID = make(map[string]evaluationMemory)
	for key, id := range ids {
		f.byID[id] = memories[key]
	}
	for _, q := range f.Questions {
		require(q.Expected != "" && ids[q.Expected] != "" && slices.Contains(q.Relevant, q.Expected), "invalid judgment for %q", q.Search)
	}
	// Use the complete associative candidate set. A lexical/graph candidate
	// promoted from rank four must not be counted as a newly introduced vector hit.
	all := f.memoryFixture
	all.Limit = protocol.MaxQueryLimit
	f.associative = make(map[string]map[string]string)
	for _, text := range controls {
		f.Questions = append(f.Questions, evaluationQuestion{Search: text})
		candidates := make(map[string]string)
		q := evaluationQuery{text, "associative", true}
		result := all.query(c, q)
		require(len(result.Matches) == result.Count, "control candidates exceed the benchmark limit")
		for _, m := range result.Matches {
			kind := "graph"
			if m.Reason.BM25 > 0 {
				kind = "lexical"
			}
			candidates[m.ID] = kind
		}
		f.associative[text] = candidates
	}
	return f
}

type cutoffScore struct {
	Hits             int            `json:"correct_source_at_3"`
	HitsByKind       map[string]int `json:"correct_by_kind"`
	Irrelevant       int            `json:"irrelevant"`
	Returned         int            `json:"answerable_returned"`
	AnyFalsePositive int            `json:"no_answer_queries_with_returns"`
	FalsePositives   int            `json:"no_answer_returns"`
	Origin           map[string]int `json:"no_answer_origins"`
}

func (f cutoffFixture) score(c cli, mode string, repetitions int) (cutoffScore, int64) {
	row := cutoffScore{Origin: make(map[string]int), HitsByKind: make(map[string]int)}
	var times []int64
	for _, question := range f.Questions {
		q := evaluationQuery{question.Search, mode, true}
		got := f.query(c, q)
		require(got.Fallback == "" || got.Fallback == "no_query_embedding", "unexpected fallback %s for %q", got.Fallback, q.text)
		f.checkRanking(q, got, f.byID)
		if question.Expected == "" && len(got.Matches) != 0 {
			row.AnyFalsePositive++
		}
		for _, m := range got.Matches {
			key := f.byID[m.ID].Key // checkRanking also verified the original source
			if question.Expected != "" {
				row.Returned++
				if key == question.Expected {
					row.Hits++
					row.HitsByKind[question.Kind]++
				}
				if !slices.Contains(question.Relevant, key) {
					row.Irrelevant++
				}
				continue
			}
			row.FalsePositives++
			origin := f.associative[q.text][m.ID]
			if origin == "" {
				origin = "vector_added"
				if m.Reason.Kind == "relationship" {
					origin = "graph_from_vector_seed"
				}
			}
			row.Origin[origin]++
		}
		for range repetitions {
			start := time.Now()
			f.query(c, q)
			times = append(times, time.Since(start).Microseconds())
		}
	}
	if len(times) == 0 {
		return row, 0
	}
	slices.Sort(times)
	return row, times[(95*len(times)+99)/100-1]
}

func setStudyCutoff(c cli, value float64) {
	decode[json.RawMessage](c.run("model", "cutoff", "--global", "--set", strconv.FormatFloat(value, 'f', -1, 64)))
}

// A candidate takes its bundle path and revision. A catalog study takes its
// install directory and alias and also measures the published default.
func runCutoffStudy(root, binary, fixtures, models, ref string, candidate bool, word2vec []string) {
	c := cli{bin: binary, db: filepath.Join(root, "sweep"), env: []string{
		"XDG_CONFIG_HOME=" + filepath.Join(root, "config"), "XDG_DATA_HOME=" + filepath.Join(root, "data"),
		"BIGBRAIN_VECTOR_MIN_COSINE=", "BIGBRAIN_VECTOR_INDEX=",
	}}
	dir, err := filepath.Abs(models)
	check(err)
	var historical *float64
	var modelPath, id, revision string
	if candidate {
		modelPath, id, revision = dir, filepath.Base(dir), ref
		c.env = append(c.env, "BIGBRAIN_EMBEDDINGS="+modelPath)
	} else {
		c.env = append(c.env, "BIGBRAIN_EMBEDDINGS=")
		decode[json.RawMessage](c.run("model", "dir", dir))
		installed := decode[[]modelcatalog.Model](c.run("model", "list"))
		index := slices.IndexFunc(installed, func(m modelcatalog.Model) bool { return m.ID == ref })
		require(index >= 0, "install %s explicitly before running the study", ref)
		entry := installed[index]
		historical, id, revision = &entry.DefaultMinCosine, entry.ID, entry.Revision
		decode[json.RawMessage](c.run("model", "use", id+"@"+revision, "--global"))
	}
	var controls map[string][]string
	readFixture(filepath.Join(fixtures, "no-answer.json"), &controls)
	require(len(controls["original"]) > 0 && len(controls["held_out"]) > 0, "expected no-answer controls for both splits")
	original := filepath.Join(fixtures, "fixture.json")
	type trial struct {
		Cutoff float64 `json:"cutoff"`
		cutoffScore
	}
	var sweep []trial
	// Freeze on the original split: maximize source hits, minimize all irrelevant
	// returns, then prefer the existing default or the highest tied candidate.
	tieTarget := 1.0
	if historical != nil {
		tieTarget = *historical
	}
	frozen := tieTarget
	func() {
		defer shutdown(c)
		f := seedCutoffFixture(c, original, controls["original"])
		bestHits, bestIrrelevant := -1, 0
		for step := 1; step <= 40; step++ {
			cut := float64(step) / 40
			setStudyCutoff(c, cut)
			score, _ := f.score(c, "hybrid", 0)
			sweep = append(sweep, trial{cut, score})
			bad := score.Irrelevant + score.FalsePositives
			if score.Hits > bestHits || score.Hits == bestHits && (bad < bestIrrelevant ||
				bad == bestIrrelevant && math.Abs(cut-tieTarget) < math.Abs(frozen-tieTarget)) {
				bestHits, bestIrrelevant, frozen = score.Hits, bad, cut
			}
		}
	}()
	fmt.Fprintf(os.Stderr, "Froze %g on the original split for %s@%s\n", frozen, id, revision)
	type measurement struct {
		Split  string   `json:"split"`
		Mode   string   `json:"mode"`
		Cutoff *float64 `json:"cutoff,omitempty"`
		cutoffScore
		P95US        int64 `json:"p95_us"`
		RSSKiB       int   `json:"daemon_rss_kib"`
		TimedQueries int   `json:"timed_queries"`
	}
	var rows []measurement
	for _, split := range []string{"original", "held_out"} {
		path := original
		if split == "held_out" {
			path = filepath.Join(fixtures, "held-out.json")
		}
		measure := func(label, mode string, cut *float64, envModel string) {
			client := c
			client.db = filepath.Join(root, split+"-"+label)
			client.env = append(slices.Clone(c.env), "BIGBRAIN_EMBEDDINGS="+envModel)
			defer shutdown(client)
			if cut == nil {
				decode[json.RawMessage](client.run("model", "cutoff", "--global", "--reset"))
			} else {
				setStudyCutoff(client, *cut)
			}
			f := seedCutoffFixture(client, path, controls[split])
			f.score(client, mode, 0) // warm all queries and populate both scopes
			score, p95 := f.score(client, mode, 5)
			if label == "catalog_default" {
				cut = historical
			}
			rows = append(rows, measurement{split, label, cut, score, p95, daemonRSSKiB(status(client).PID), 5 * len(f.Questions)})
		}
		measure("associative", "associative", nil, "")
		if historical != nil {
			measure("catalog_default", "hybrid", nil, "")
		}
		if historical == nil || *historical != frozen {
			measure("frozen", "hybrid", &frozen, modelPath)
		}
		if len(word2vec) > 0 {
			legacy, err := filepath.Abs(word2vec[0])
			check(err)
			measure("word2vec_default", "hybrid", nil, legacy)
		}
	}
	check(json.NewEncoder(os.Stdout).Encode(map[string]any{
		"id": id, "revision": revision, "frozen": frozen, "historical": historical,
		"original_sweep": sweep, "measurements": rows,
	}))
}

// Reuse one seeded database: equal retrieval scores break ties on generated
// memory IDs. Restart the daemon to switch encoders and their frozen cutoffs.
func compareRetrieval(root, binary, fixture string, bundleCutoffs []string) {
	c := cli{bin: binary, db: filepath.Join(root, "comparison"), env: []string{
		"XDG_CONFIG_HOME=" + filepath.Join(root, "config"), "XDG_DATA_HOME=" + filepath.Join(root, "data"),
		"BIGBRAIN_EMBEDDINGS=", "BIGBRAIN_VECTOR_MIN_COSINE=", "BIGBRAIN_VECTOR_INDEX=",
	}}
	defer c.run("shutdown")
	f := seedCutoffFixture(c, fixture, nil)
	type row struct {
		Model  string   `json:"model"`
		Cutoff *float64 `json:"cutoff,omitempty"`
		cutoffScore
	}
	control, _ := f.score(c, "associative", 0)
	rows := []row{{"associative", nil, control}}
	for i := 0; i < len(bundleCutoffs); i += 2 {
		shutdown(c)
		path, err := filepath.Abs(bundleCutoffs[i])
		check(err)
		cut, err := strconv.ParseFloat(bundleCutoffs[i+1], 64)
		check(err)
		client := c
		client.env = append(slices.Clone(c.env), "BIGBRAIN_EMBEDDINGS="+path, "BIGBRAIN_VECTOR_MIN_COSINE="+bundleCutoffs[i+1])
		score, _ := f.score(client, "hybrid", 0)
		rows = append(rows, row{path, &cut, score})
	}
	check(json.NewEncoder(os.Stdout).Encode(rows))
}
