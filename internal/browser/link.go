package browser

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync/atomic"
	"time"
)

var ErrFixedScope = errors.New("stop sharing and choose tabs and capture access again in the extension")
var linkedTabID = regexp.MustCompile(`^tab-[a-z0-9-]{8,60}$`)
var linkedRef = regexp.MustCompile(`^[A-Za-z0-9-]{3,128}$`)

type linkScope struct {
	Tabs   []Tab `json:"tabs"`
	Visual bool  `json:"visual_capture"`
}

func (scope linkScope) session(ctx context.Context) (Session, error) {
	if len(scope.Tabs) == 0 || len(scope.Tabs) > 20 {
		return Session{}, errors.New("share between one and twenty browser tabs")
	}
	session := Session{Mode: ModeExtension, Headed: true, Paused: true, VisualCapture: scope.Visual}
	for _, tab := range scope.Tabs {
		if !linkedTabID.MatchString(tab.ID) || tab.Title != "" {
			return Session{}, errors.New("provide only opaque tab identities and site origins")
		}
		origin, err := ResolveOrigin(ctx, tab.URL, nil)
		if err != nil {
			return Session{}, err
		}
		tab.URL = origin.URL
		session.SelectedTabs = append(session.SelectedTabs, tab)
		if !slices.Contains(session.Origins, origin) {
			session.Origins = append(session.Origins, origin)
		}
	}
	return session, nil
}

type linkReply struct {
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type linkedDriver struct {
	driverCommands
	session Session
	out     *json.Encoder
	replies chan linkReply
	done    <-chan struct{}
	cancel  context.CancelFunc
	nextID  uint64
	waiting atomic.Uint64
}

// ServeExtension accepts a fixed, user-selected scope over the local web
// host's private pipes. The normal token-protected controller socket remains
// the only tool entry point. Losing the host revokes the entire session.
func ServeExtension(parent context.Context, store *Store, input io.ReadCloser, output io.Writer) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	defer input.Close()
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), maxSidecarResponseBytes)
	var scope linkScope
	if !scanner.Scan() || len(scanner.Bytes()) > 4096 || !json.Valid(scanner.Bytes()) || decodeParams(scanner.Bytes(), &scope) != nil {
		return errors.New("invalid browser sharing request")
	}
	session, err := scope.session(ctx)
	if err != nil {
		return err
	}
	session, err = store.start(session)
	if err != nil {
		return err
	}
	defer func() { _, _ = store.Stop(session.ID); removeToken(store, session.ID) }()
	_, token, err := CreateToken(store, session.ID)
	if err != nil {
		return err
	}
	driver := &linkedDriver{session: session, out: json.NewEncoder(output), replies: make(chan linkReply), done: ctx.Done(), cancel: cancel}
	driver.driverCommands.call = driver.call
	service, err := NewService(ServiceConfig{Store: store, SessionID: session.ID, Token: token, Socket: SocketPath(store, session.ID), Driver: driver})
	if err != nil {
		return err
	}
	go func() {
		defer cancel()
		for scanner.Scan() {
			var reply linkReply
			if !json.Valid(scanner.Bytes()) || decodeParams(scanner.Bytes(), &reply) != nil || reply.ID == 0 || !driver.waiting.CompareAndSwap(reply.ID, 0) ||
				(reply.Error == "") == (len(reply.Result) == 0) {
				return
			}
			select {
			case driver.replies <- reply:
			case <-ctx.Done():
				return
			}
		}
	}()
	return service.Run(ctx)
}

func (d *linkedDriver) Close() error          { d.cancel(); return nil }
func (d *linkedDriver) Done() <-chan struct{} { return d.done }
func (d *linkedDriver) CandidateTabs(context.Context) ([]Tab, error) {
	return slices.Clone(d.session.SelectedTabs), nil
}
func (d *linkedDriver) SetOrigins(_ context.Context, origins []Origin) error {
	if !slices.Equal(d.session.Origins, origins) {
		return ErrFixedScope
	}
	return d.publish("ready", d.session)
}

func (d *linkedDriver) publish(event string, s Session) error {
	if err := d.out.Encode(map[string]any{"event": event, "session": s, "policy": PolicyDigest(s)}); err != nil {
		d.cancel()
		return errors.New("browser host disconnected")
	}
	return nil
}

func (d *linkedDriver) setAccess(ctx context.Context, paused bool) error {
	var ack struct {
		Paused *bool `json:"paused"`
	}
	if err := d.call(ctx, "access", map[string]bool{"paused": paused}, &ack); err != nil {
		return err
	}
	if ack.Paused == nil || *ack.Paused != paused {
		d.cancel()
		return errors.New("browser access change was not acknowledged")
	}
	return nil
}

// Never transmit the registered local path to an extension or page.
func (d *linkedDriver) Upload(ctx context.Context, tabID, ref, path string) (Snapshot, error) {
	const maximum = 2 << 20
	actual, err := canonicalRegularFile(path, maximum)
	if err != nil || actual != path {
		return Snapshot{}, errors.New("choose an unchanged regular file up to 2 MiB for extension upload")
	}
	f, err := os.Open(path)
	if err != nil {
		return Snapshot{}, errors.New("the shared file is unavailable")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maximum+1))
	if err != nil || len(data) > maximum {
		return Snapshot{}, errors.New("unable to read the selected upload within 2 MiB")
	}
	var result Snapshot
	err = d.call(ctx, "upload", map[string]any{"tab_id": tabID, "ref": ref, "name": filepath.Base(path), "data": data}, &result)
	return result, err
}

var linkFailures = map[string]string{
	"paused":    "browser paused for manual takeover. Wait for explicit resume and inspect a new snapshot",
	"stale":     "the page or target changed. Inspect a fresh snapshot and verify the effect before deciding what remains",
	"scope":     "tab or site no longer shared. Check access in the extension",
	"private":   "private or sensitive browser control. To sign in, use browser_sign_in for a password the user saved for this site; otherwise pause for the user to sign in",
	"signin":    "no saved password for this site, or the page is not HTTPS. Pause for the user to sign in or to add the site in Settings > Secure Store",
	"blocked":   "the browser blocked this operation. Check the shared sites and use a separate transfer or capture approval",
	"hidden":    "Chrome can only take a picture of the tab the person has in front, once they have clicked the Bag of Noids icon there. Give them the rest of the answer, and ask them to open that tab and click the Bag of Noids icon in the toolbar if they still want the picture",
	"choice":    "choose one unambiguous available option in a single-select field. Read the page again or ask the user if the choice is unclear",
	"timeout":   "the page did not settle. Inspect current state before continuing",
	"uncertain": "the browser may already have acted. Verify the outcome before continuing. Do not repeat the action",
}

func (d *linkedDriver) call(ctx context.Context, method string, params, target any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.nextID++
	id := d.nextID
	d.waiting.Store(id)
	unknown := func() error {
		d.cancel()
		return errors.New("browser link interrupted. The outcome may be unknown. Verify effects before starting another task")
	}
	if err := d.out.Encode(map[string]any{"id": id, "method": method, "params": params}); err != nil {
		return unknown()
	}
	timer := time.NewTimer(22 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return unknown()
	case <-d.done:
		return unknown()
	case <-timer.C:
		return unknown()
	case reply := <-d.replies:
		if reply.ID != id {
			return unknown()
		}
		if reply.Error != "" {
			if message, ok := linkFailures[reply.Error]; ok {
				return errors.New(message)
			}
			return unknown()
		}
		if bytes.Equal(reply.Result, []byte("null")) || decodeParams(reply.Result, target) != nil {
			return unknown()
		}
		if view, ok := target.(*Snapshot); ok {
			var request struct {
				TabID string `json:"tab_id"`
			}
			raw, _ := json.Marshal(params)
			if json.Unmarshal(raw, &request) != nil || view.TabID != request.TabID || !d.session.allowsTabURL(view.TabID, view.URL) ||
				len(view.Text) > 65536 || len(view.Elements) > 128 || len(view.Title) > 512 {
				return unknown()
			}
			origin, err := CanonicalOrigin(view.URL)
			if err != nil {
				return unknown()
			}
			view.URL = origin.URL
			seen := map[string]bool{}
			focused := false
			for _, e := range view.Elements {
				if e.Focused && focused {
					return unknown()
				}
				focused = focused || e.Focused
				if !linkedRef.MatchString(e.Ref) || seen[e.Ref] || len(e.Name) > 512 || len(e.Role) > 64 || e.Sensitive {
					return unknown()
				}
				seen[e.Ref] = true
			}
		}
		if download, ok := target.(*Download); ok && (len(download.Data) > 2<<20 || len(download.Name) > 256) {
			return errors.New("browser download exceeds the extension transfer limit")
		}
		return nil
	}
}
