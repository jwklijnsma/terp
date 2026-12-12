package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jwklijnsma/terp/app/engines"
	"github.com/jwklijnsma/terp/app/http/middleware"
	"github.com/jwklijnsma/terp/app/i18n"
	"github.com/jwklijnsma/terp/app/inputs"
	"github.com/jwklijnsma/terp/app/jobs"
)

// maxText is the largest pasted text, question or scope file (1 MiB).
const maxText = 1 << 20

type createRequest struct {
	Engine  string         `json:"engine"`
	Input   jobs.UserInput `json:"input"`
	Options map[string]any `json:"options"`
	Lang    string         `json:"lang"`
	Server  string         `json:"server"`
}

// ListJobs returns jobs, newest first. Filters: ?engine= &status= &limit=
func (d *Deps) ListJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"jobs": d.Store.List(q.Get("engine"), q.Get("status"), limit)})
}

// GetJob returns one job with its full result.
func (d *Deps) GetJob(w http.ResponseWriter, r *http.Request) {
	j, ok := d.job(w, r)
	if !ok {
		return
	}
	middleware.WriteJSON(w, http.StatusOK, j)
}

// CreateJob starts a job. JSON body, or multipart/form-data with a "file" part for
// uploads (fields: engine, options as JSON, lang, server).
func (d *Deps) CreateJob(w http.ResponseWriter, r *http.Request) {
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	var (
		req  createRequest
		file *uploadedFile
		err  error
	)
	if ct == "multipart/form-data" {
		req, file, err = d.readMultipart(w, r)
		if file != nil {
			defer os.Remove(file.tmp)
		}
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, 2*maxText)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		err = dec.Decode(&req)
	}
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			d.fail(w, r, http.StatusRequestEntityTooLarge, "errors.too_large", "max", strconv.FormatInt(d.Config.MaxUploadMB, 10))
			return
		}
		d.fail(w, r, http.StatusBadRequest, "errors.bad_request", "detail", err.Error())
		return
	}

	job, status, key, args := d.buildJob(r, req, file)
	if key != "" {
		d.fail(w, r, status, key, args...)
		return
	}
	if file != nil {
		dir := filepath.Join(d.Store.WorkDir(job.ID), inputs.UploadName)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			d.fail(w, r, http.StatusInternalServerError, "errors.internal")
			return
		}
		if err := moveFile(file.tmp, filepath.Join(dir, inputs.SafeName(file.name))); err != nil {
			os.RemoveAll(d.Store.Dir(job.ID))
			d.fail(w, r, http.StatusInternalServerError, "errors.internal")
			return
		}
	}
	if err := d.Queue.Submit(job); err != nil {
		if errors.Is(err, jobs.ErrQueueFull) {
			d.fail(w, r, http.StatusServiceUnavailable, "errors.queue_full")
			return
		}
		d.fail(w, r, http.StatusInternalServerError, "errors.internal")
		return
	}
	saved, _ := d.Store.Get(job.ID)
	w.Header().Set("Location", "/api/v1/jobs/"+job.ID)
	middleware.WriteJSON(w, http.StatusCreated, saved)
}

// buildJob validates a request. On a problem it returns an HTTP status and a
// translation key with its arguments.
func (d *Deps) buildJob(r *http.Request, req createRequest, file *uploadedFile) (*jobs.Job, int, string, []string) {
	bad := func(detail string) (*jobs.Job, int, string, []string) {
		return nil, http.StatusBadRequest, "errors.bad_request", []string{"detail", detail}
	}
	e, err := engines.Get(req.Engine)
	if err != nil {
		return nil, http.StatusBadRequest, "errors.engine_unknown", []string{"engine", req.Engine}
	}
	if d.EngineStatus != nil {
		if s, ok := d.EngineStatus(r.Context())[e.ID]; ok && s != "ok" {
			return nil, http.StatusConflict, "errors.engine_unavailable", []string{"reason", s}
		}
	}
	in := req.Input
	if file != nil {
		in.Kind, in.Filename = engines.InputUpload, file.name
	}
	if !e.Accepts(in.Kind) {
		return nil, http.StatusBadRequest, "errors.input_not_accepted", []string{"kind", in.Kind}
	}
	clean := jobs.UserInput{Kind: in.Kind}
	switch in.Kind {
	case engines.InputUpload:
		if file == nil {
			return bad("upload a file in the \"file\" field")
		}
		clean.Filename = inputs.SafeName(in.Filename)
	case engines.InputGit:
		if err := inputs.ValidateGitURL(in.URL); err != nil {
			return bad(err.Error())
		}
		if err := inputs.ValidateRef(in.Ref); err != nil {
			return bad(err.Error())
		}
		clean.URL, clean.Ref = in.URL, in.Ref
	case engines.InputPath:
		if _, err := inputs.ResolveRepoPath(d.Config.ReposDir, in.Path); err != nil {
			return bad(err.Error())
		}
		clean.Path = in.Path
	case engines.InputText, engines.InputQuestion, engines.InputScope:
		if strings.TrimSpace(in.Text) == "" {
			return bad("the text is empty")
		}
		if len(in.Text) > maxText || !utf8.ValidString(in.Text) {
			return bad("the text must be UTF-8 and at most 1 MiB")
		}
		clean.Text = in.Text
		if in.Kind == engines.InputText {
			clean.Filename = inputs.SafeName(in.Filename)
		}
	case engines.InputPR:
		if err := inputs.ValidatePR(in.Forge, in.Repo, in.Number); err != nil {
			return bad(err.Error())
		}
		clean.Forge, clean.Repo, clean.Number = in.Forge, in.Repo, in.Number
	case engines.InputNetworks:
		nets, err := inputs.ParseNetworks(in.Networks)
		if err != nil {
			return bad(err.Error())
		}
		clean.Networks = nets
	}

	opts, err := e.CleanOptions(req.Options)
	if err != nil {
		return bad(err.Error())
	}
	// PenLocal-lite "run" fires real tools at real targets: only when the admin
	// switched it on, and only with a scope file that says what is allowed.
	if e.ID == "pentest" && opts["mode"] != "demo" {
		if !d.Config.EnablePentest {
			return nil, http.StatusForbidden, "errors.pentest_disabled", nil
		}
		if clean.Kind != engines.InputScope {
			return bad("plan and run need a scope file")
		}
	}

	lang := d.Lang.FromRequest(r)
	if req.Lang != "" {
		lang = i18n.Normalize(req.Lang, lang)
	}
	server := ""
	for _, n := range d.Servers.Names() {
		if n == req.Server {
			server = n
		}
	}
	return &jobs.Job{
		ID: jobs.NewID(), Engine: e.ID, Input: clean, Options: opts, Lang: lang,
		Server: server, CreatedAt: time.Now().UTC(),
	}, 0, "", nil
}

type uploadedFile struct {
	name string
	tmp  string
}

func (d *Deps) readMultipart(w http.ResponseWriter, r *http.Request) (createRequest, *uploadedFile, error) {
	var req createRequest
	r.Body = http.MaxBytesReader(w, r.Body, d.Config.MaxUploadMB<<20+maxText)
	mr, err := r.MultipartReader()
	if err != nil {
		return req, nil, err
	}
	var file *uploadedFile
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return req, file, err
		}
		switch part.FormName() {
		case "file":
			if file != nil {
				return req, file, errors.New("only one file per job")
			}
			tmp, err := os.CreateTemp(filepath.Join(d.Config.DataDir, "jobs"), ".upload-*")
			if err != nil {
				return req, nil, err
			}
			file = &uploadedFile{name: part.FileName(), tmp: tmp.Name()}
			_, err = io.Copy(tmp, part)
			if cerr := tmp.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return req, file, err
			}
		default:
			b, err := io.ReadAll(io.LimitReader(part, maxText+1))
			if err != nil {
				return req, file, err
			}
			if len(b) > maxText {
				return req, file, errors.New("form field too long")
			}
			v := string(b)
			switch part.FormName() {
			case "engine":
				req.Engine = v
			case "lang":
				req.Lang = v
			case "server":
				req.Server = v
			case "options":
				if strings.TrimSpace(v) != "" {
					if err := json.Unmarshal(b, &req.Options); err != nil {
						return req, file, errors.New("options must be a JSON object")
					}
				}
			}
		}
	}
	if file == nil {
		return req, nil, errors.New("no file in the upload")
	}
	return req, file, nil
}

// CancelJob stops a queued or running job.
func (d *Deps) CancelJob(w http.ResponseWriter, r *http.Request) {
	if _, ok := d.job(w, r); !ok {
		return
	}
	j, err := d.Queue.Cancel(r.PathValue("id"))
	if err != nil {
		d.fail(w, r, http.StatusConflict, "errors.not_cancellable")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, j)
}

// DeleteJob removes a finished job and its files.
func (d *Deps) DeleteJob(w http.ResponseWriter, r *http.Request) {
	if _, ok := d.job(w, r); !ok {
		return
	}
	if err := d.Store.Delete(r.PathValue("id")); err != nil {
		d.fail(w, r, http.StatusConflict, "errors.still_running")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// JobLog returns the last 256 KiB of the job log as text.
func (d *Deps) JobLog(w http.ResponseWriter, r *http.Request) {
	j, ok := d.job(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	f, err := os.Open(d.Store.LogPath(j.ID))
	if err != nil {
		return // no log yet: empty body
	}
	defer f.Close()
	const tail = 256 << 10
	if st, err := f.Stat(); err == nil && st.Size() > tail {
		_, _ = f.Seek(st.Size()-tail, io.SeekStart)
	}
	_, _ = io.Copy(w, f)
}

// JobFile downloads one report file from the job's out folder.
func (d *Deps) JobFile(w http.ResponseWriter, r *http.Request) {
	j, ok := d.job(w, r)
	if !ok {
		return
	}
	root, err := filepath.EvalSymlinks(d.Store.OutDir(j.ID))
	if err != nil {
		d.fail(w, r, http.StatusNotFound, "errors.file_not_found")
		return
	}
	rel := r.PathValue("name")
	p := filepath.Join(root, filepath.Clean("/"+rel))
	real, err := filepath.EvalSymlinks(p)
	if err != nil || !strings.HasPrefix(real, root+string(os.PathSeparator)) {
		d.fail(w, r, http.StatusNotFound, "errors.file_not_found")
		return
	}
	st, err := os.Stat(real)
	if err != nil || !st.Mode().IsRegular() {
		d.fail(w, r, http.StatusNotFound, "errors.file_not_found")
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(real)}))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, real)
}

func (d *Deps) job(w http.ResponseWriter, r *http.Request) (jobs.Job, bool) {
	id := r.PathValue("id")
	if !jobs.ValidID(id) {
		d.fail(w, r, http.StatusNotFound, "errors.job_not_found")
		return jobs.Job{}, false
	}
	j, err := d.Store.Get(id)
	if err != nil {
		d.fail(w, r, http.StatusNotFound, "errors.job_not_found")
		return jobs.Job{}, false
	}
	return j, true
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
