package daemon

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ewertonls/bigbrain/internal/protocol"
	"github.com/ewertonls/bigbrain/internal/store"
)

// The acceptance build can install barriers around commit and acknowledgment.
var configureStore = func(*store.Store) {}

func Serve(dbDir string) (err error) {
	ready := func(error) {}
	var lock *os.File
	if os.Getenv(inheritedEnv) == "1" {
		lock = os.NewFile(3, "inherited database lock")
		pipe := os.NewFile(4, "daemon readiness pipe")
		ready = func(startErr error) {
			if pipe == nil {
				return
			}
			_ = protocol.Encode(pipe, struct{}{}, startErr)
			pipe.Close()
			pipe = nil
		}
	}
	defer func() { ready(err) }()

	t, err := databaseTarget(dbDir, true)
	if err != nil {
		if lock != nil {
			lock.Close()
		}
		return protocol.NewError("STARTUP_FAILED", err.Error())
	}
	if lock != nil {
		defer lock.Close()
		info, statErr := lock.Stat()
		expected, dirErr := os.Lstat(t.lockPath())
		if statErr != nil || dirErr != nil || !os.SameFile(info, expected) {
			return protocol.NewError("STARTUP_FAILED", "The inherited ownership lock does not match the database.")
		}
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return protocol.NewError("DATABASE_BUSY", "Another daemon owns this database.")
		}
	} else {
		lock, err = takeLock(t, true)
		if err != nil {
			return protocol.NewError("STARTUP_FAILED", err.Error())
		}
		if lock == nil {
			return protocol.NewError("DATABASE_BUSY", "Another daemon owns this database.")
		}
		defer lock.Close()
	}
	if err := clearStaleSocket(t); err != nil {
		return protocol.NewError("STARTUP_FAILED", err.Error())
	}
	dbFile := DatabaseFile(t.dir)
	info, err := os.Lstat(dbFile)
	if err == nil && (!info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid())) {
		return protocol.NewError("STARTUP_FAILED", "The database must be a regular file owned by this user.")
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return protocol.NewError("STARTUP_FAILED", err.Error())
	}
	database, err := store.Open(dbFile)
	if err != nil {
		return err
	}
	closed := false
	defer func() {
		if !closed {
			database.Close()
		}
	}()
	configureStore(database)
	state := &serverState{
		database: database,
		stop:     make(chan struct{}),
		identity: protocol.StatusResult{
			Running: true, State: "running", DatabaseID: t.id, InstanceID: rand.Text(), PID: os.Getpid(),
		},
	}
	if err := writeInstance(t, state.identity); err != nil {
		return protocol.NewError("STARTUP_FAILED", err.Error())
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: t.socket, Net: "unix"})
	if err != nil {
		return protocol.NewError("STARTUP_FAILED", err.Error())
	}
	defer listener.Close()
	if err := os.Chmod(t.socket, 0o600); err != nil {
		return protocol.NewError("STARTUP_FAILED", err.Error())
	}
	server := &http.Server{
		Handler:           state.routes(),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       5 * time.Second,
	}
	serveError := make(chan error, 1)
	go func() { serveError <- server.Serve(listener) }()
	signals, stopSignal := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignal()
	log.Printf("Daemon ready for database %s (instance %s, PID %d)", t.id, state.identity.InstanceID, state.identity.PID)
	ready(nil)
	select {
	case <-state.stop:
	case <-signals.Done():
	case err = <-serveError:
	}
	state.drain()
	log.Printf("Daemon draining accepted requests (instance %s)", state.identity.InstanceID)
	state.inflight.Wait()
	database.Close()
	closed = true
	if shutdownErr := server.Shutdown(context.Background()); err == nil {
		err = shutdownErr
	}
	log.Printf("Daemon stopped (instance %s)", state.identity.InstanceID)
	return err
}

type serverState struct {
	identity protocol.StatusResult
	stop     chan struct{}

	mu       sync.Mutex
	draining bool
	inflight sync.WaitGroup

	// A single connection serializes all work, including read transactions.
	databaseMu sync.Mutex
	database   *store.Store
}

func (s *serverState) drain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.draining {
		s.draining = true
		close(s.stop)
	}
}

func (s *serverState) beginRequest() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.draining {
		return false
	}
	s.inflight.Add(1)
	return true
}

func (s *serverState) routes() http.Handler {
	return s.routesWithLearning(
		learningRoute{"evidence-record-v1", operation(s, s.database.RecordEvidence)},
		learningRoute{"evidence-read-v1", operation(s, s.database.ReadEvidence)},
		learningRoute{"experience-start-v1", operation(s, s.database.StartExperience)},
		learningRoute{"experience-read-v1", operation(s, s.database.ReadExperience)},
		learningRoute{"experience-list-v1", operation(s, s.database.ListExperiences)},
		learningRoute{"experience-inspect-v1", operation(s, s.database.InspectExperience)},
		learningRoute{"learning-prepare-v1", operation(s, s.database.PrepareLearning)},
		learningRoute{"learning-submit-v1", operation(s, s.database.SubmitLearning)},
		learningRoute{"procedure-submit-v1", operation(s, s.database.SubmitProcedure)},
		learningRoute{"knowledge-qualify-v1", operation(s, s.database.QualifyKnowledge)},
		learningRoute{"knowledge-read-v1", operation(s, s.readLegacyKnowledge)},
		learningRoute{"knowledge-read-structured-v1", operation(s, s.database.ReadKnowledge)},
		learningRoute{"knowledge-notices-v1", operation(s, s.database.PublicationNotices)},
		learningRoute{"knowledge-restore-prepare-v1", operation(s, s.database.PrepareRestore)},
		learningRoute{"knowledge-revise-v1", operation(s, s.database.ReviseKnowledge)},
		learningRoute{"knowledge-reconcile-v1", operation(s, s.database.ReconcileKnowledge)},
		learningRoute{"knowledge-publication-preview-v1", operation(s, s.database.PreviewKnowledgePublication)},
		learningRoute{"knowledge-publish-v1", operation(s, s.database.PublishKnowledge)},
		learningRoute{"procedure-publication-preview-v1", operation(s, s.database.PreviewProcedurePublication)},
		learningRoute{"procedure-publish-v1", operation(s, s.database.PublishProcedure)},
		learningRoute{"skill-draft-v1", operation(s, s.database.PrepareSkillDraft)},
		learningRoute{"knowledge-delete-v1", operation(s, s.database.DeleteKnowledge)},
		learningRoute{"preference-declare-v1", operation(s, s.database.DeclarePreference)},
		learningRoute{"preference-read-v1", operation(s, s.database.ReadPreference)},
		learningRoute{"preference-delete-v1", operation(s, s.database.DeletePreference)},
		learningRoute{"task-preference-advice-v1", operation(s, s.database.PreferenceAdvice)},
		learningRoute{"task-procedure-advice-v1", operation(s, s.database.ProcedureAdvice)},
		learningRoute{"task-advice-v1", operation(s, s.database.TaskAdviceV1)},
		learningRoute{"task-transfer-advice-v1", operation(s, s.database.TaskAdvice)},
		learningRoute{"attempt-record-v1", operation(s, s.database.RecordAttempt)},
		learningRoute{"application-record-v1", s.applicationRoute("")},
		learningRoute{"application-transfer-record-v1", s.applicationRoute("global")},
		learningRoute{"application-read-v1", operation(s, s.database.ReadApplication)},
		learningRoute{"outcome-assess-v1", operation(s, s.database.AssessOutcome)},
	)
}

func (s *serverState) applicationRoute(knowledgeScope string) http.HandlerFunc {
	return operation(s, func(req protocol.ApplicationRecordRequest) (protocol.WriteResult, error) {
		if req.KnowledgeScope != knowledgeScope {
			return protocol.WriteResult{}, protocol.NewError("INVALID_SCOPE", "Select the application operation for the saved knowledge scope.")
		}
		return s.database.RecordApplication(req)
	})
}

func (s *serverState) readLegacyKnowledge(r protocol.KnowledgeReadRequest) (protocol.KnowledgeReadResult, error) {
	result, err := s.database.ReadKnowledge(r)
	if err == nil && (result.Revision.KnowledgeKind == "procedure" || result.Revision.Procedure != nil) {
		return protocol.KnowledgeReadResult{}, protocol.NewError("UNSUPPORTED_CAPABILITY", "Upgrade the client to inspect the complete procedure with knowledge-read-structured-v1.")
	}
	return result, err
}

type learningRoute struct {
	name    string
	handler http.HandlerFunc
}

// The wire contract fixes the access class. Only a registered handler makes a
// capability available on this build.
func learningAccess(name string) string {
	switch name {
	case "experience-read-v1", "experience-list-v1", "experience-inspect-v1", "evidence-read-v1", "application-read-v1", "learning-prepare-v1", "knowledge-read-v1", "knowledge-read-structured-v1", "knowledge-restore-prepare-v1",
		"knowledge-publication-preview-v1", "knowledge-notices-v1", "task-advice-v1", "task-transfer-advice-v1",
		"preference-read-v1", "task-preference-advice-v1", "task-procedure-advice-v1", "procedure-publication-preview-v1", "skill-draft-v1":
		return "read"
	case "evidence-record-v1", "experience-start-v1", "attempt-record-v1", "outcome-assess-v1", "learning-submit-v1",
		"knowledge-qualify-v1", "application-record-v1", "application-transfer-record-v1", "knowledge-revise-v1", "knowledge-reconcile-v1", "knowledge-publish-v1", "knowledge-delete-v1",
		"preference-declare-v1", "preference-delete-v1", "procedure-submit-v1", "procedure-publish-v1":
		return "write"
	}
	return ""
}

func supportsLearning(caps *protocol.Capabilities, name string) bool {
	if caps != nil {
		switch learningAccess(name) {
		case "read":
			return slices.Contains(caps.Read, name)
		case "write":
			return slices.Contains(caps.Write, name)
		}
	}
	return false
}

func (s *serverState) routesWithLearning(routes ...learningRoute) http.Handler {
	mux := http.NewServeMux()
	caps := protocol.Capabilities{Read: []string{}, Write: []string{}}
	for _, route := range routes {
		switch learningAccess(route.name) {
		case "read":
			caps.Read = append(caps.Read, route.name)
		case "write":
			caps.Write = append(caps.Write, route.name)
		default:
			panic("unrecognized learning route: " + route.name)
		}
		mux.HandleFunc("POST /v1/"+route.name, route.handler)
	}
	slices.Sort(caps.Read)
	slices.Sort(caps.Write)
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		status := s.identity
		status.Capabilities = &caps
		s.mu.Lock()
		if s.draining {
			status.State = "draining"
		}
		s.mu.Unlock()
		respond(w, status, nil)
	})
	mux.HandleFunc("POST /v1/record", operation(s, s.database.Record))
	mux.HandleFunc("POST /v1/consolidate", operation(s, s.database.Consolidate))
	mux.HandleFunc("POST /v1/publish", operation(s, s.database.Publish))
	mux.HandleFunc("POST /v1/feedback", operation(s, s.database.Feedback))
	mux.HandleFunc("POST /v1/forget", operation(s, s.database.Forget))
	mux.HandleFunc("POST /v1/review-weight", operation(s, s.database.ReviewWeight))
	mux.HandleFunc("POST /v1/feedback-history", operation(s, s.database.FeedbackHistory))
	mux.HandleFunc("POST /v1/reconcile", operation(s, s.database.Reconcile))
	mux.HandleFunc("POST /v1/link", operation(s, s.database.Link))
	mux.HandleFunc("POST /v1/invalidate", operation(s, s.database.Invalidate))
	mux.HandleFunc("POST /v1/delete", operation(s, s.database.Delete))
	mux.HandleFunc("POST /v1/browse", operation(s, s.database.Browse))
	mux.HandleFunc("POST /v1/history", operation(s, s.database.History))
	mux.HandleFunc("POST /v1/model-status", requestOperation(s, func(_ http.ResponseWriter, _ *http.Request, req protocol.ModelStatusRequest) (protocol.ActiveModel, error) {
		return s.database.ModelStatus(req)
	}))
	mux.HandleFunc("POST /v1/query", requestOperation(s, s.queryWithProgress))
	mux.HandleFunc("POST /v1/shutdown", func(w http.ResponseWriter, r *http.Request) {
		if err := s.verifyRequest(r); err != nil {
			respond(w, nil, err)
			return
		}
		s.drain()
		respond(w, struct{}{}, nil)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		respond(w, nil, protocol.NewError("INVALID_REQUEST", "Unknown BigBrain endpoint or HTTP method."))
	})
	return mux
}

func (s *serverState) verifyRequest(r *http.Request) error {
	if r.Header.Get(versionHeader) != strconv.Itoa(protocol.Version) {
		return protocol.NewError("VERSION_MISMATCH", "Use CLI and daemon from the same BigBrain build.")
	}
	if r.Header.Get(instanceHeader) != s.identity.InstanceID {
		return protocol.NewError("INSTANCE_CHANGED", "The daemon instance changed. For a write, retry with the saved request and key.")
	}
	return nil
}

func operation[Request interface{ Validate() error }, Result any](s *serverState, execute func(Request) (Result, error)) http.HandlerFunc {
	return requestOperation(s, func(_ http.ResponseWriter, _ *http.Request, req Request) (Result, error) {
		s.databaseMu.Lock()
		defer s.databaseMu.Unlock()
		return execute(req)
	})
}

func requestOperation[Request interface{ Validate() error }, Result any](s *serverState, execute func(http.ResponseWriter, *http.Request, Request) (Result, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.verifyRequest(r); err != nil {
			respond(w, nil, err)
			return
		}
		if !s.beginRequest() {
			respond(w, nil, shuttingDownError())
			return
		}
		defer s.inflight.Done()
		var request Request
		learning := strings.HasSuffix(r.URL.Path, "-v1")
		if learning {
			if err := protocol.DecodeLearningRequest(r.Body, &request); err != nil {
				respond(w, nil, err)
				return
			}
		} else {
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, protocol.MaxBodyBytes))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF {
				respond(w, nil, protocol.NewError("INVALID_REQUEST", "Expected one valid JSON object for this operation."))
				return
			}
		}
		if err := request.Validate(); err != nil {
			respond(w, nil, err)
			return
		}
		result, err := execute(w, r, request)
		if learning && err == nil {
			var body bytes.Buffer
			if err := protocol.Encode(&body, result, nil); err != nil {
				respond(w, nil, err)
				return
			}
			if body.Len() > protocol.MaxLearningResponseBytes {
				respond(w, nil, protocol.NewError("INVALID_RESPONSE", "Learning result exceeds the maximum envelope size."))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body.Bytes())
			return
		}
		respond(w, result, err)
	}
}

func respond(w http.ResponseWriter, result any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		var responseError *protocol.Error
		status := http.StatusInternalServerError
		if errors.As(err, &responseError) {
			switch responseError.Code {
			case "SHUTTING_DOWN":
				status = http.StatusServiceUnavailable
			case "RESOURCE_DELETED":
				status = http.StatusGone
			case "ALREADY_INVALIDATED", "IDEMPOTENCY_CONFLICT", "INSTANCE_CHANGED", "VERSION_MISMATCH",
				"STALE_REVISION", "STALE_SNAPSHOT", "REVIEW_REQUIRED":
				status = http.StatusConflict
			default:
				status = http.StatusBadRequest
			}
		} else {
			log.Printf("Database operation failed: %v", err)
		}
		w.WriteHeader(status)
	}
	_ = protocol.Encode(w, result, err)
}

func shuttingDownError() error {
	return protocol.NewError("SHUTTING_DOWN", "The daemon is finishing accepted requests. Retry once shutdown completes.")
}

func readInstance(t target) (protocol.StatusResult, error) {
	var identity protocol.StatusResult
	file, err := openPrivateFile(t.instancePath(), syscall.O_RDONLY)
	if err != nil {
		return identity, err
	}
	defer file.Close()
	err = json.NewDecoder(io.LimitReader(file, 4096)).Decode(&identity)
	return identity, err
}

func writeInstance(t target, identity protocol.StatusResult) error {
	file, err := os.CreateTemp(t.dir, ".daemon-instance-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(identity)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), t.instancePath())
}

func clearStaleSocket(t target) error {
	info, err := os.Lstat(t.socket)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	identity, err := readInstance(t)
	if err != nil || identity.DatabaseID != t.id || identity.InstanceID == "" || identity.PID < 1 ||
		info.Mode()&os.ModeSocket == 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("cannot verify which instance owns the socket at %s", t.socket)
	}
	conn, err := net.DialTimeout("unix", t.socket, time.Second)
	if err == nil {
		conn.Close()
		return fmt.Errorf("an instance is still reachable at %s", t.socket)
	}
	if !socketAbsent(err) {
		return fmt.Errorf("cannot verify that the socket is stale: %w", err)
	}
	if err := os.Remove(t.socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
