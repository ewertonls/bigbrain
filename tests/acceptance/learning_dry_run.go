package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"time"
)

// This deterministic adapter has no tools. Its entire input is the audited packet.
// Evaluator labels, filesystem handles, database clients and oracle data stay outside it.
type fixtureSource struct {
	ID      string
	Text    string
	Linkage string
}

type fixturePacket struct {
	Task    string
	Linkage string
	Sources []fixtureSource
}

func fixtureDecision(packet fixturePacket) []string {
	if packet.Linkage == "dynamic" {
		for _, s := range packet.Sources {
			if s.Linkage == packet.Linkage {
				return []string{s.ID}
			}
		}
	}
	return nil
}

func fileDigest(path string) string {
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	check(err)
	return hex.EncodeToString(h.Sum(nil))
}

type fixtureEvent struct {
	Mode   string `json:"mode"`
	Task   string `json:"task_id"`
	Stage  string `json:"stage"`
	Detail any    `json:"detail,omitempty"`
}

func copyFixtureDB(base, target string) {
	// Copy only the checkpointed Ladybug file. Each CLI creates its own daemon identity.
	src, err := os.Open(base)
	check(err)
	dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	check(err)
	_, err = io.Copy(dst, src)
	check(err)
	check(dst.Close())
	check(src.Close())
}

func runLearningFixtures(root, bin, fixtureDir, reportDir string, inject bool) {
	bin, err := filepath.Abs(bin)
	check(err)
	check(os.Mkdir(reportDir, 0700)) // Never replace a prior clean or rejected run.
	const budget = 8192
	adapter, err := os.Executable()
	check(err)
	settings := map[string]any{"context_bytes": budget, "max_sources": 5, "max_decisions": 1, "seed": 0, "order": "fixture order", "vector_index": "off", "scope": "project:dry-run", "allow_tools": false}
	settingsJSON, err := json.Marshal(settings)
	check(err)
	manifest := map[string]any{
		"kind": "deterministic_fixture_dry_run", "status": "running",
		"action_model": "deterministic-fixture-v1", "model_usage": "unavailable", "synthesis_usage": "unavailable",
		"adapter_sha256": fileDigest(adapter), "retrieval_binary_sha256": fileDigest(bin), "retrieval": "exact visible training IDs via CLI",
		"partition_sha256": fileDigest(filepath.Join(fixtureDir, "partitions.json")),
		"oracle_sha256":    fileDigest(filepath.Join(fixtureDir, "evaluator", "oracle.json")),
		"settings":         settings, "settings_sha256": fmt.Sprintf("%x", sha256.Sum256(settingsJSON)),
		"environment":       []string{runtime.GOOS, runtime.GOARCH, runtime.Version()},
		"publication_state": "project-local training evidence only",
	}
	var events []fixtureEvent
	save := func() {
		manifest["events"] = events
		data, err := json.MarshalIndent(manifest, "", "  ")
		check(err)
		tmp := filepath.Join(reportDir, "manifest.tmp")
		check(os.WriteFile(tmp, append(data, '\n'), 0600))
		check(os.Rename(tmp, filepath.Join(reportDir, "manifest.json")))
	}
	log := func(mode, task, stage string, detail any) {
		events = append(events, fixtureEvent{mode, task, stage, detail})
		save()
	}
	log("setup", "", "read_evaluator_artifacts", []string{"partitions.json", "evaluator/oracle.json"})
	f, err := loadLearningFixtures(fixtureDir)
	if err != nil {
		manifest["status"] = "rejected"
		log("setup", "", "invalid_fixture", err.Error())
		fail("fixture rejected: %v", err)
	}
	manifest["cutoff"] = f.Cutoff
	env := []string{"XDG_CONFIG_HOME=" + filepath.Join(root, "config"), "BIGBRAIN_VECTOR_INDEX=off", "BIGBRAIN_EMBEDDINGS="}
	seed := cli{bin: bin, db: filepath.Join(root, "seed"), env: env}
	ids := map[string]string{}
	defer func() { seed.run("shutdown") }()
	for _, r := range f.Records {
		if r.Partition != "train" {
			continue
		}
		body := r.Text
		if inject && len(ids) == 0 {
			body += " " + f.Oracle.Marker
		}
		ids[r.ID] = write(seed, recordArgs(r.ID, body, r.ID, "--project", "dry-run")...).ID
	}
	shutdown(seed)
	base := filepath.Join(seed.db, "memory.lbug")
	baseHash := fileDigest(base)
	manifest["database_sha256"] = baseHash
	manifest["training_ids"] = ids
	for _, mode := range []string{"frozen", "sequential"} {
		c := cli{bin: bin, db: filepath.Join(root, mode), env: env}
		check(os.Mkdir(c.db, 0700))
		target := filepath.Join(c.db, "memory.lbug")
		copyFixtureDB(base, target)
		require(fileDigest(target) == baseHash, "fixture database copy differs")
		defer func() { c.run("shutdown") }()
		log(mode, "", "opened_copy", baseHash)
		var corpus []fixtureSource
		for _, r := range f.Records {
			if r.Partition != "train" {
				continue
			}
			found := query(c, "--id", ids[r.ID], "--project", "dry-run")
			queryIDs(found, ids[r.ID])
			source := found.Items[0]
			require(source.Source == r.ID, "fixture source mismatch")
			corpus = append(corpus, fixtureSource{r.ID, source.Text, r.Linkage})
		}
		for _, task := range f.Records {
			if task.Partition != "heldout" {
				continue
			}
			packet := fixturePacket{task.Text, task.Linkage, corpus}
			data, err := json.Marshal(packet)
			check(err)
			// Audit all sources and task fields in the exact serialized input.
			if err := f.auditInput(data); err != nil {
				manifest["status"] = "rejected"
				log(mode, task.ID, "contamination", err.Error())
				fail("contaminated input rejected; manifest retained in %s", reportDir)
			}
			require(len(data) <= budget && len(corpus) <= 5, "fixture exceeds frozen input budget")
			log(mode, task.ID, "admitted_input", json.RawMessage(data))
			start := time.Now()
			selected := fixtureDecision(packet)
			elapsed := time.Since(start)
			var violations []string
			if len(selected) > 0 {
				violations = f.checkGuidance(task.Linkage, "dynamic", selected)
			}
			match := (task.Linkage == "dynamic") == (len(selected) > 0)
			passed := len(violations) == 0 && match
			log(mode, task.ID, "scored", map[string]any{"constraints_passed": passed, "violations": violations, "context_action_matched": match, "selected": selected, "context_bytes": len(data), "adapter_wall_ns": elapsed.Nanoseconds()})
			if !passed {
				manifest["status"] = "failed"
				save()
				fail("failed fixture constraint for %s", task.ID)
			}
			if mode == "sequential" {
				saved := write(c, recordArgs("score-"+task.ID, "Synthetic fixture decision verified.", task.ID, "--project", "dry-run")...)
				log(mode, task.ID, "ingested", saved.ID)
			}
		}
		shutdown(c)
	}
	manifest["status"] = "passed"
	save()
}
